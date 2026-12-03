package manager

import (
	"context"
	"fmt"
	"sync"
	"time"

	"auto-khong-che/internal/auto"
	"auto-khong-che/internal/ipc"
	"auto-khong-che/internal/launcher"
	"auto-khong-che/internal/model"
	"auto-khong-che/internal/store"
)

const maxLogEntries = 200

// Manager điều phối vòng đời cửa sổ game, TCP IPC, não Auto Khống Chế và trạng thái realtime.
type Manager struct {
	baseDir string
	store   *store.Store
	coord   *auto.Coordinator
	hub     *ipc.Hub

	mu       sync.RWMutex
	runtimes map[int]*model.AccountRuntime
	logs     []model.LogEntry
	onChange func()

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func New(baseDir string, st *store.Store, requestedTCPPort int, onChange func()) (*Manager, error) {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		baseDir:  baseDir,
		store:    st,
		coord:    auto.NewCoordinator(),
		runtimes: make(map[int]*model.AccountRuntime),
		logs:     make([]model.LogEntry, 0, maxLogEntries),
		onChange: onChange,
		ctx:      ctx,
		cancel:   cancel,
	}

	// Nạp trước cấu hình tất cả acc vào coordinator
	settings := st.GetSettings()
	for _, acc := range st.ListAccounts() {
		m.coord.UpdateConfig(acc.ID, acc.Auto, settings.SharedPinnedTargets, acc.AutoEnabled)
		m.runtimes[acc.ID] = newIdleRuntime(acc)
	}

	hub, err := ipc.Start(requestedTCPPort, ipc.Callbacks{
		OnHello:       m.handleHello,
		OnState:       m.handleState,
		OnScanResult:  m.handleScanResult,
		OnManualEvent: m.handleManualEvent,
		OnDisconnect:  m.handleDisconnect,
	})
	if err != nil {
		cancel()
		return nil, err
	}
	m.hub = hub

	m.wg.Add(1)
	go m.watchdogLoop()
	m.AddLog("info", 0, fmt.Sprintf("Khởi động TCP IPC Hub tại 127.0.0.1:%d", hub.Port()))
	return m, nil
}

func newIdleRuntime(acc model.Account) *model.AccountRuntime {
	return &model.AccountRuntime{
		AccountID:      acc.ID,
		WindowVisible:  acc.WindowVisible,
		MapID:          -1,
		ZoneID:         -1,
		LastScanMapID:  -1,
		LastScanZoneID: -1,
		ControlMode:    model.ControlAutoActive,
		StatusBadge:    "idle",
		StatusText:     "Chưa mở",
		LastScanChars:  []model.ScannedCharDTO{},
	}
}

func (m *Manager) TCPPort() int {
	if m.hub == nil {
		return 0
	}
	return m.hub.Port()
}

func (m *Manager) Close() {
	m.cancel()
	m.StopAll()
	if m.hub != nil {
		m.hub.Close()
	}
	m.wg.Wait()
}

func (m *Manager) notifyChanged() {
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *Manager) AddLog(level string, accID int, msg string) {
	entry := model.LogEntry{
		Time:      time.Now().Format("15:04:05"),
		Level:     level,
		AccountID: accID,
		Message:   msg,
	}
	m.mu.Lock()
	if len(m.logs) >= maxLogEntries {
		copy(m.logs, m.logs[1:])
		m.logs[len(m.logs)-1] = entry
	} else {
		m.logs = append(m.logs, entry)
	}
	m.mu.Unlock()
	m.notifyChanged()
}

func (m *Manager) ClearLogs() {
	m.mu.Lock()
	m.logs = m.logs[:0]
	m.mu.Unlock()
	m.notifyChanged()
}

func (m *Manager) GetLogs() []model.LogEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.LogEntry, len(m.logs))
	copy(out, m.logs)
	return out
}

func (m *Manager) SnapshotRuntimes() map[int]model.AccountRuntime {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[int]model.AccountRuntime, len(m.runtimes))
	for id, rt := range m.runtimes {
		cp := *rt
		cp.LastScanChars = append([]model.ScannedCharDTO(nil), rt.LastScanChars...)
		out[id] = cp
	}
	return out
}

func (m *Manager) ensureRuntimeLocked(accID int) *model.AccountRuntime {
	rt, ok := m.runtimes[accID]
	if !ok {
		rt = &model.AccountRuntime{
			AccountID:      accID,
			WindowVisible:  true,
			MapID:          -1,
			ZoneID:         -1,
			LastScanMapID:  -1,
			LastScanZoneID: -1,
			ControlMode:    model.ControlAutoActive,
			StatusBadge:    "idle",
			StatusText:     "Chưa mở",
			LastScanChars:  []model.ScannedCharDTO{},
		}
		m.runtimes[accID] = rt
	}
	return rt
}

func (m *Manager) SyncAccountConfig(accID int) {
	acc, ok := m.store.GetAccount(accID)
	if !ok {
		return
	}
	settings := m.store.GetSettings()
	m.coord.UpdateConfig(acc.ID, acc.Auto, settings.SharedPinnedTargets, acc.AutoEnabled)
	if m.hub != nil && m.hub.IsConnected(acc.ID) {
		m.hub.SendSyncConfig(m.coord.BuildSyncConfig(acc.ID))
	}
	m.notifyChanged()
}

func (m *Manager) SyncAllAccountsConfig() {
	settings := m.store.GetSettings()
	for _, acc := range m.store.ListAccounts() {
		m.coord.UpdateConfig(acc.ID, acc.Auto, settings.SharedPinnedTargets, acc.AutoEnabled)
		if m.hub != nil && m.hub.IsConnected(acc.ID) {
			m.hub.SendSyncConfig(m.coord.BuildSyncConfig(acc.ID))
		}
	}
	m.notifyChanged()
}

func (m *Manager) handleHello(msg model.HelloMsg) {
	acc, ok := m.store.GetAccount(msg.AccountID)
	if ok {
		settings := m.store.GetSettings()
		m.coord.UpdateConfig(acc.ID, acc.Auto, settings.SharedPinnedTargets, acc.AutoEnabled)
	}
	m.coord.OnClientHello(msg.AccountID)

	m.mu.Lock()
	rt := m.ensureRuntimeLocked(msg.AccountID)
	rt.Running = true
	rt.IPCConnected = true
	if msg.PID > 0 {
		rt.PID = uint32(msg.PID)
	}
	if msg.CharName != "" {
		rt.CharName = msg.CharName
	}
	rt.StatusBadge = "connected"
	rt.StatusText = "Đã nối IPC"
	rt.LastError = ""
	m.mu.Unlock()

	if m.hub != nil {
		m.hub.SendSyncConfig(m.coord.BuildSyncConfig(msg.AccountID))
	}
	m.AddLog("ok", msg.AccountID, fmt.Sprintf("Acc #%d đã nối Unity IPC (PID %d)", msg.AccountID, msg.PID))
}

func (m *Manager) handleState(msg model.StateMsg) {
	out := m.coord.OnTickState(msg)
	if len(out.Actions) > 0 && m.hub != nil {
		m.hub.SendCmdBatch(model.CmdBatchMsg{
			Type:      "cmd",
			AccountID: msg.AccountID,
			Actions:   out.Actions,
		})
	}

	nowMs := time.Now().UnixMilli()
	badge, text := formatRuntimeStatus(msg, out)

	m.mu.Lock()
	rt := m.ensureRuntimeLocked(msg.AccountID)
	rt.Running = true
	rt.IPCConnected = true
	rt.InGameConnected = msg.Connected
	rt.LastTickAtMs = nowMs
	if msg.Connected {
		rt.CharID = msg.Me.CharID
		if msg.Me.Name != "" {
			rt.CharName = msg.Me.Name
		}
		rt.Planet = msg.Me.Planet
		rt.MapID = msg.Me.MapID
		rt.ZoneID = msg.Me.ZoneID
		rt.HP = msg.Me.HP
		rt.MaxHP = msg.Me.MaxHP
		rt.MP = msg.Me.MP
		rt.MeDead = msg.Me.MeDead
		rt.CFlag = msg.Me.CFlag
		rt.NearbyCount = len(msg.Chars)
		// Cập nhật luôn danh sách người trong khu realtime để Radar luôn tươi
		rt.LastScanMapID = msg.Me.MapID
		rt.LastScanZoneID = msg.Me.ZoneID
		rt.LastScanAtMs = nowMs
		rt.LastScanChars = append(rt.LastScanChars[:0], msg.Chars...)
	}
	rt.ControlMode = out.ControlMode
	rt.StatusBadge = badge
	rt.StatusText = text
	if len(out.Actions) > 0 {
		rt.LastAction = out.Actions[0].Kind
	}
	m.mu.Unlock()

	if out.TransitionLog != "" {
		m.AddLog("info", msg.AccountID, fmt.Sprintf("Acc #%d: %s", msg.AccountID, text))
	} else {
		m.notifyChanged()
	}
}

func (m *Manager) handleScanResult(msg model.ScanResultMsg) {
	nowMs := time.Now().UnixMilli()
	m.mu.Lock()
	rt := m.ensureRuntimeLocked(msg.AccountID)
	rt.LastScanMapID = msg.MapID
	rt.LastScanZoneID = msg.ZoneID
	rt.LastScanAtMs = nowMs
	rt.LastScanChars = append(rt.LastScanChars[:0], msg.Chars...)
	rt.NearbyCount = len(msg.Chars)
	m.mu.Unlock()
	m.AddLog("ok", msg.AccountID, fmt.Sprintf("Acc #%d quét map %d khu %d: %d nhân vật", msg.AccountID, msg.MapID, msg.ZoneID, len(msg.Chars)))
}

func (m *Manager) handleManualEvent(msg model.ManualEventMsg) {
	yieldMs := m.store.GetSettings().ManualYieldMs
	mode := m.coord.OnManualEvent(msg, yieldMs)

	m.mu.Lock()
	rt := m.ensureRuntimeLocked(msg.AccountID)
	rt.ControlMode = mode
	if mode == model.ControlManualMapOverride {
		rt.StatusBadge = "manual"
		rt.StatusText = fmt.Sprintf("Tay đổi map (%d) — Đã nhường", msg.NewMapID)
	} else {
		rt.StatusBadge = "yield"
		rt.StatusText = "Đang nhường thao tác tay"
	}
	m.mu.Unlock()

	if m.hub != nil && m.hub.IsConnected(msg.AccountID) {
		m.hub.SendSyncConfig(m.coord.BuildSyncConfig(msg.AccountID))
	}
	m.AddLog("warn", msg.AccountID, fmt.Sprintf("Acc #%d thao tác tay (%s) -> %s", msg.AccountID, msg.Kind, mode))
}

func (m *Manager) handleDisconnect(accountID int) {
	m.mu.Lock()
	rt := m.ensureRuntimeLocked(accountID)
	rt.IPCConnected = false
	rt.InGameConnected = false
	if rt.PID > 0 && launcher.IsProcessAlive(rt.PID) {
		rt.StatusBadge = "warn"
		rt.StatusText = "Mất nối IPC (chờ reconnect)"
	} else {
		rt.Running = false
		rt.PID = 0
		rt.HWND = 0
		rt.StatusBadge = "idle"
		rt.StatusText = "Đã tắt"
	}
	m.mu.Unlock()
	m.AddLog("warn", accountID, fmt.Sprintf("Acc #%d ngắt kết nối IPC", accountID))
}

func (m *Manager) watchdogLoop() {
	defer m.wg.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.pollProcesses()
		}
	}
}

func (m *Manager) pollProcesses() {
	changed := false
	m.mu.Lock()
	for _, rt := range m.runtimes {
		if !rt.Running || rt.PID == 0 {
			continue
		}
		if !launcher.IsProcessAlive(rt.PID) {
			rt.Running = false
			rt.IPCConnected = false
			rt.InGameConnected = false
			rt.PID = 0
			rt.HWND = 0
			rt.MemoryMB = 0
			rt.StatusBadge = "idle"
			rt.StatusText = "Đã đóng"
			changed = true
			continue
		}
		if rt.HWND == 0 {
			if h := launcher.FindAnyMainWindowByPID(rt.PID); h != 0 {
				rt.HWND = uint64(h)
				rt.WindowVisible = launcher.IsWindowVisible(h)
				changed = true
			}
		} else {
			vis := launcher.IsWindowVisible(uintptr(rt.HWND))
			if vis != rt.WindowVisible {
				rt.WindowVisible = vis
				changed = true
			}
		}
		mem := launcher.GetProcessMemoryMB(rt.PID)
		if mem != rt.MemoryMB {
			rt.MemoryMB = mem
			changed = true
		}
	}
	m.mu.Unlock()
	if changed {
		m.notifyChanged()
	}
}

func formatRuntimeStatus(msg model.StateMsg, out auto.TickOutput) (string, string) {
	if !msg.Connected {
		return "warn", "Chờ vào game"
	}
	if out.ControlMode == model.ControlManualMapOverride {
		return "manual", "Nhường tay (đổi map)"
	}
	if out.ControlMode == model.ControlManualYield {
		return "yield", "Nhường thao tác tay"
	}
	switch out.GobackDecision.Kind {
	case auto.GobackGoHome:
		return "goback", "Chết → Về nhà"
	case auto.GobackGotoMap:
		return "goback", fmt.Sprintf("Đang về Map %d", out.GobackDecision.MapID)
	case auto.GobackChangeZone:
		return "goback", fmt.Sprintf("Đang vào Khu %d", out.GobackDecision.ZoneID)
	}
	switch out.CombatDecision.Kind {
	case auto.CombatSetFlag:
		return "combat", "Đang bật cờ đen"
	case auto.CombatGotoPlayer:
		return "combat", fmt.Sprintf("Đuổi ID %d", out.CombatDecision.TargetCharID)
	case auto.CombatMoveTo:
		return "combat", fmt.Sprintf("Áp sát ID %d", out.CombatDecision.TargetCharID)
	case auto.CombatCastCC:
		return "cc", fmt.Sprintf("Khống chế ID %d", out.CombatDecision.TargetCharID)
	case auto.CombatCastDPS:
		return "dps", fmt.Sprintf("Đánh thường ID %d", out.CombatDecision.TargetCharID)
	case auto.CombatNone:
		if msg.Me.MeDead {
			return "dead", "Đang chết"
		}
		return "ready", "Auto tắt (tự do)"
	default:
		if out.CombatDecision.Reason == "no_enabled_pins" {
			return "ready", "Sẵn sàng (chưa ghim)"
		}
		if out.CombatDecision.Reason == "caster_mob_hold" {
			return "cc", "Đang giữ Trói"
		}
		if out.CombatDecision.Reason == "target_monkey_invul" {
			return "ready", "Chờ hết bất tử"
		}
		return "ready", "Đang canh mục tiêu"
	}
}
