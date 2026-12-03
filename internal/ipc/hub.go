package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"auto-khong-che/internal/model"
)

const (
	MaxLineBytes = 65536
	writeTimeout = 3 * time.Second
)

// Callbacks các sự kiện nhận từ client Unity AutoPro250.exe.
type Callbacks struct {
	OnHello       func(msg model.HelloMsg)
	OnState       func(msg model.StateMsg)
	OnScanResult  func(msg model.ScanResultMsg)
	OnManualEvent func(msg model.ManualEventMsg)
	OnDisconnect  func(accountID int)
}

type clientConn struct {
	accountID int
	conn      net.Conn
	writeMu   sync.Mutex
	closed    bool
}

func (c *clientConn) sendLine(payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed {
		return errors.New("client đã đóng")
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := c.conn.Write(payload); err != nil {
		return err
	}
	return nil
}

func (c *clientConn) close() {
	c.writeMu.Lock()
	if c.closed {
		c.writeMu.Unlock()
		return
	}
	c.closed = true
	conn := c.conn
	c.writeMu.Unlock()
	_ = conn.Close()
}

// Hub máy chủ TCP JSON-line hai chiều nối với nhiều cửa sổ AutoPro250.exe.
type Hub struct {
	mu      sync.RWMutex
	ln      net.Listener
	port    int
	cb      Callbacks
	clients map[int]*clientConn
	all     map[*clientConn]struct{}
	closed  bool
	wg      sync.WaitGroup
}

func Start(requestedPort int, cb Callbacks) (*Hub, error) {
	addr := fmt.Sprintf("127.0.0.1:%d", requestedPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil && requestedPort > 0 {
		for p := requestedPort + 1; p <= requestedPort+20 && p <= 65535; p++ {
			if ln2, err2 := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err2 == nil {
				ln = ln2
				err = nil
				break
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("mở TCP IPC hub thất bại: %w", err)
	}
	tcpAddr, _ := ln.Addr().(*net.TCPAddr)
	port := requestedPort
	if tcpAddr != nil {
		port = tcpAddr.Port
	}
	h := &Hub{
		ln:      ln,
		port:    port,
		cb:      cb,
		clients: make(map[int]*clientConn),
		all:     make(map[*clientConn]struct{}),
	}
	h.wg.Add(1)
	go h.acceptLoop()
	return h, nil
}

func (h *Hub) Port() int {
	return h.port
}

func (h *Hub) IsConnected(accountID int) bool {
	h.mu.RLock()
	_, ok := h.clients[accountID]
	h.mu.RUnlock()
	return ok
}

func (h *Hub) SendSyncConfig(msg model.SyncConfigMsg) bool {
	msg.Type = "sync_config"
	return h.sendJSON(msg.AccountID, msg)
}

func (h *Hub) SendCmdBatch(msg model.CmdBatchMsg) bool {
	if len(msg.Actions) == 0 {
		return false
	}
	msg.Type = "cmd"
	return h.sendJSON(msg.AccountID, msg)
}

func (h *Hub) SendSingleAction(accountID int, action model.ActionItem) bool {
	return h.SendCmdBatch(model.CmdBatchMsg{
		Type:      "cmd",
		AccountID: accountID,
		Actions:   []model.ActionItem{action},
	})
}

func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	ln := h.ln
	conns := make([]*clientConn, 0, len(h.all))
	for c := range h.all {
		conns = append(conns, c)
	}
	h.clients = make(map[int]*clientConn)
	h.all = make(map[*clientConn]struct{})
	h.mu.Unlock()

	if ln != nil {
		_ = ln.Close()
	}
	for _, c := range conns {
		c.close()
	}
	h.wg.Wait()
}

func (h *Hub) sendJSON(accountID int, v interface{}) bool {
	if accountID <= 0 {
		return false
	}
	h.mu.RLock()
	c := h.clients[accountID]
	h.mu.RUnlock()
	if c == nil {
		return false
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return false
	}
	raw = append(raw, '\n')
	if err := c.sendLine(raw); err != nil {
		c.close()
		return false
	}
	return true
}

func (h *Hub) acceptLoop() {
	defer h.wg.Done()
	for {
		conn, err := h.ln.Accept()
		if err != nil {
			h.mu.RLock()
			closed := h.closed
			h.mu.RUnlock()
			if closed {
				return
			}
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
			_ = tc.SetKeepAlive(true)
			_ = tc.SetKeepAlivePeriod(20 * time.Second)
		}
		cc := &clientConn{conn: conn}
		h.mu.Lock()
		if h.closed {
			h.mu.Unlock()
			cc.close()
			return
		}
		h.all[cc] = struct{}{}
		h.mu.Unlock()

		h.wg.Add(1)
		go h.readLoop(cc)
	}
}

func (h *Hub) readLoop(cc *clientConn) {
	defer h.wg.Done()
	defer h.unregister(cc)

	reader := bufio.NewReaderSize(cc.conn, 8192)
	for {
		line, err := readBoundedLine(reader, MaxLineBytes)
		if err != nil {
			return
		}
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
		if trimmed == "" || trimmed[0] != '{' {
			continue
		}
		h.handleLine(cc, []byte(trimmed))
	}
}

func (h *Hub) handleLine(cc *clientConn, raw []byte) {
	var env model.InboundEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return
	}
	msgType := strings.ToLower(strings.TrimSpace(env.Type))
	if env.AccountID > 0 {
		h.bindAccount(cc, env.AccountID)
	}

	switch msgType {
	case "hello":
		var msg model.HelloMsg
		if json.Unmarshal(raw, &msg) == nil && msg.AccountID > 0 {
			h.bindAccount(cc, msg.AccountID)
			if h.cb.OnHello != nil {
				h.cb.OnHello(msg)
			}
		}
	case "state":
		var msg model.StateMsg
		if json.Unmarshal(raw, &msg) == nil && msg.AccountID > 0 {
			if h.cb.OnState != nil {
				h.cb.OnState(msg)
			}
		}
	case "scan_result":
		var msg model.ScanResultMsg
		if json.Unmarshal(raw, &msg) == nil && msg.AccountID > 0 {
			if h.cb.OnScanResult != nil {
				h.cb.OnScanResult(msg)
			}
		}
	case "manual_event":
		var msg model.ManualEventMsg
		if json.Unmarshal(raw, &msg) == nil && msg.AccountID > 0 {
			if h.cb.OnManualEvent != nil {
				h.cb.OnManualEvent(msg)
			}
		}
	}
}

func (h *Hub) bindAccount(cc *clientConn, accountID int) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	if cc.accountID == accountID && h.clients[accountID] == cc {
		h.mu.Unlock()
		return
	}
	if cc.accountID > 0 && h.clients[cc.accountID] == cc {
		delete(h.clients, cc.accountID)
	}
	prev := h.clients[accountID]
	cc.accountID = accountID
	h.clients[accountID] = cc
	h.mu.Unlock()

	if prev != nil && prev != cc {
		prev.close()
	}
}

func (h *Hub) unregister(cc *clientConn) {
	h.mu.Lock()
	delete(h.all, cc)
	accID := cc.accountID
	notify := false
	if accID > 0 && h.clients[accID] == cc {
		delete(h.clients, accID)
		notify = !h.closed
	}
	h.mu.Unlock()
	cc.close()
	if notify && h.cb.OnDisconnect != nil {
		h.cb.OnDisconnect(accID)
	}
}

func readBoundedLine(r *bufio.Reader, limit int) (string, error) {
	var buf []byte
	overflow := false
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return "", err
		}
		if !overflow {
			if len(buf)+len(chunk) > limit {
				overflow = true
				buf = nil
			} else {
				buf = append(buf, chunk...)
			}
		}
		if !isPrefix {
			if overflow {
				return "", nil
			}
			return string(buf), nil
		}
	}
}
