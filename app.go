package main

import (
	"encoding/json"
	"sync"
	"time"

	"auto-khong-che/internal/manager"
	"auto-khong-che/internal/model"
	"auto-khong-che/internal/store"
)

// App giữ trạng thái HTTP/SSE và cầu nối tới Store + Manager.
type App struct {
	baseDir  string
	store    *store.Store
	mgr      *manager.Manager
	httpPort int
	tcpPort  int

	mu         sync.Mutex
	sseClients map[chan []byte]struct{}
	notifyCh   chan struct{}
	stopCh     chan struct{}
	closed     bool
	shutdownFn func()
}

func NewApp(baseDir string, st *store.Store) *App {
	a := &App{
		baseDir:    baseDir,
		store:      st,
		sseClients: make(map[chan []byte]struct{}),
		notifyCh:   make(chan struct{}, 1),
		stopCh:     make(chan struct{}),
	}
	go a.broadcastLoop()
	return a
}

func (a *App) BindManager(m *manager.Manager) {
	a.mgr = m
}

func (a *App) SetPorts(httpPort, tcpPort int) {
	a.httpPort = httpPort
	a.tcpPort = tcpPort
}

func (a *App) SetShutdownFunc(fn func()) {
	a.shutdownFn = fn
}

func (a *App) Close() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	close(a.stopCh)
	for ch := range a.sseClients {
		close(ch)
		delete(a.sseClients, ch)
	}
	a.mu.Unlock()
}

func (a *App) TriggerBroadcast() {
	select {
	case a.notifyCh <- struct{}{}:
	default:
	}
}

func (a *App) subscribeSSE() chan []byte {
	ch := make(chan []byte, 4)
	a.mu.Lock()
	if !a.closed {
		a.sseClients[ch] = struct{}{}
	} else {
		close(ch)
	}
	a.mu.Unlock()
	return ch
}

func (a *App) unsubscribeSSE(ch chan []byte) {
	a.mu.Lock()
	if _, ok := a.sseClients[ch]; ok {
		delete(a.sseClients, ch)
		close(ch)
	}
	a.mu.Unlock()
}

func (a *App) broadcastLoop() {
	var timer *time.Timer
	var timerC <-chan time.Time

	for {
		select {
		case <-a.stopCh:
			if timer != nil {
				timer.Stop()
			}
			return
		case <-a.notifyCh:
			if timer == nil {
				timer = time.NewTimer(140 * time.Millisecond)
				timerC = timer.C
			}
		case <-timerC:
			timer = nil
			timerC = nil
			a.pushSnapshotToAll()
		}
	}
}

func (a *App) pushSnapshotToAll() {
	a.mu.Lock()
	count := len(a.sseClients)
	a.mu.Unlock()
	if count == 0 {
		return
	}
	payload, err := json.Marshal(a.BuildSnapshot())
	if err != nil {
		return
	}
	a.mu.Lock()
	for ch := range a.sseClients {
		select {
		case ch <- payload:
		default:
			// Bỏ bản cũ nếu client đọc chậm, giữ kênh không bao giờ nghẽn
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- payload:
			default:
			}
		}
	}
	a.mu.Unlock()
}

// AccountPublicDTO tài khoản gửi ra Web UI (tuyệt đối không kèm mật khẩu thật).
type AccountPublicDTO struct {
	ID            int                       `json:"id"`
	Username      string                    `json:"username"`
	HasPassword   bool                      `json:"hasPassword"`
	ServerID      int                       `json:"serverId"`
	CustomServer  string                    `json:"customServer,omitempty"`
	UseProxy      bool                      `json:"useProxy"`
	Proxy         string                    `json:"proxy,omitempty"`
	Note          string                    `json:"note,omitempty"`
	AutoEnabled   bool                      `json:"autoEnabled"`
	WindowVisible bool                      `json:"windowVisible"`
	Auto          model.AccountAutoSettings `json:"auto"`
}

// SnapshotPayload toàn bộ dữ liệu realtime của màn hình combat.
type SnapshotPayload struct {
	HTTPPort int                          `json:"httpPort"`
	TCPPort  int                          `json:"tcpPort"`
	Settings model.Settings               `json:"settings"`
	Servers  []model.ServerConfig         `json:"servers"`
	Accounts []AccountPublicDTO           `json:"accounts"`
	Runtimes map[int]model.AccountRuntime `json:"runtimes"`
	Logs     []model.LogEntry             `json:"logs"`
}

func (a *App) BuildSnapshot() SnapshotPayload {
	rawAccs := a.store.ListAccounts()
	accs := make([]AccountPublicDTO, len(rawAccs))
	for i, acc := range rawAccs {
		accs[i] = AccountPublicDTO{
			ID:            acc.ID,
			Username:      acc.Username,
			HasPassword:   acc.Password != "" || acc.PasswordEnc != "",
			ServerID:      acc.ServerID,
			CustomServer:  acc.CustomServer,
			UseProxy:      acc.UseProxy,
			Proxy:         acc.Proxy,
			Note:          acc.Note,
			AutoEnabled:   acc.AutoEnabled,
			WindowVisible: acc.WindowVisible,
			Auto:          acc.Auto.Clone(),
		}
	}
	var runtimes map[int]model.AccountRuntime
	var logs []model.LogEntry
	if a.mgr != nil {
		runtimes = a.mgr.SnapshotRuntimes()
		logs = a.mgr.GetLogs()
	} else {
		runtimes = map[int]model.AccountRuntime{}
		logs = []model.LogEntry{}
	}
	return SnapshotPayload{
		HTTPPort: a.httpPort,
		TCPPort:  a.tcpPort,
		Settings: a.store.GetSettings(),
		Servers:  a.store.ListServers(),
		Accounts: accs,
		Runtimes: runtimes,
		Logs:     logs,
	}
}
