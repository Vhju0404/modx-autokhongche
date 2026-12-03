package manager

import (
	"fmt"
	"strings"

	"auto-khong-che/internal/launcher"
	"auto-khong-che/internal/model"
)

// StartAccounts mở đồng loạt (có giãn nhịp jitter) các tab game AutoPro250.exe.
func (m *Manager) StartAccounts(ids []int) (int, []string) {
	settings := m.store.GetSettings()
	started := 0
	errs := make([]string, 0)

	for _, id := range ids {
		acc, ok := m.store.GetAccount(id)
		if !ok {
			errs = append(errs, fmt.Sprintf("Không tìm thấy acc #%d", id))
			continue
		}
		m.mu.RLock()
		rt := m.runtimes[id]
		alreadyAlive := rt != nil && rt.Running && rt.PID > 0 && launcher.IsProcessAlive(rt.PID)
		m.mu.RUnlock()
		if alreadyAlive {
			continue
		}

		srv, hasSrv := m.store.FindServer(acc.ServerID)
		m.coord.UpdateConfig(acc.ID, acc.Auto, settings.SharedPinnedTargets, acc.AutoEnabled)

		res, err := launcher.StartGame(launcher.LaunchSpec{
			Context:       m.ctx,
			BaseDir:       m.baseDir,
			ClientExePath: settings.ClientExePath,
			Account:       acc,
			Server:        srv,
			HasServer:     hasSrv,
			IPCPort:       m.TCPPort(),
			WindowWidth:   settings.WindowWidth,
			WindowHeight:  settings.WindowHeight,
			LaunchGapMs:   settings.LaunchGapMs,
			PrivacyMode:   settings.PrivacyMode,
			BindJob:       true,
			OnWindowReady: func(pid uint32, hwnd uintptr) {
				m.mu.Lock()
				r := m.ensureRuntimeLocked(id)
				if r.PID == pid {
					r.HWND = uint64(hwnd)
					r.WindowVisible = launcher.IsWindowVisible(hwnd)
				}
				m.mu.Unlock()
				m.notifyChanged()
			},
		})
		if err != nil {
			m.mu.Lock()
			r := m.ensureRuntimeLocked(id)
			r.StatusBadge = "error"
			r.StatusText = "Lỗi mở game"
			r.LastError = err.Error()
			m.mu.Unlock()
			m.AddLog("error", id, fmt.Sprintf("Mở acc #%d (%s) lỗi: %v", id, acc.Username, err))
			errs = append(errs, fmt.Sprintf("#%d: %v", id, err))
			continue
		}

		m.mu.Lock()
		r := m.ensureRuntimeLocked(id)
		r.Running = true
		r.PID = res.PID
		r.HWND = 0
		r.WindowVisible = acc.WindowVisible
		r.StatusBadge = "starting"
		r.StatusText = "Đang khởi động..."
		r.LastError = ""
		m.mu.Unlock()
		started++
		m.AddLog("ok", id, fmt.Sprintf("Đã mở tab game acc #%d (PID %d)", id, res.PID))
	}
	m.notifyChanged()
	return started, errs
}

func (m *Manager) StopAccounts(ids []int) int {
	stopped := 0
	for _, id := range ids {
		m.mu.Lock()
		rt, ok := m.runtimes[id]
		var pid uint32
		if ok {
			pid = rt.PID
			rt.Running = false
			rt.IPCConnected = false
			rt.InGameConnected = false
			rt.PID = 0
			rt.HWND = 0
			rt.MemoryMB = 0
			rt.StatusBadge = "idle"
			rt.StatusText = "Đã tắt"
		}
		m.mu.Unlock()
		if pid > 0 {
			_ = launcher.KillProcess(pid)
			stopped++
			m.AddLog("info", id, fmt.Sprintf("Đã tắt tab acc #%d (PID %d)", id, pid))
		}
	}
	m.notifyChanged()
	return stopped
}

func (m *Manager) StopAll() int {
	m.mu.RLock()
	ids := make([]int, 0, len(m.runtimes))
	for id, rt := range m.runtimes {
		if rt.Running || rt.PID > 0 {
			ids = append(ids, id)
		}
	}
	m.mu.RUnlock()
	return m.StopAccounts(ids)
}

func (m *Manager) RemoveAccountRuntime(id int) {
	m.StopAccounts([]int{id})
	m.coord.RemoveSession(id)
	m.mu.Lock()
	delete(m.runtimes, id)
	m.mu.Unlock()
	m.notifyChanged()
}

func (m *Manager) EnsureAccountRuntime(acc model.Account) {
	m.mu.Lock()
	if _, ok := m.runtimes[acc.ID]; !ok {
		m.runtimes[acc.ID] = newIdleRuntime(acc)
	}
	m.mu.Unlock()
	m.SyncAccountConfig(acc.ID)
}

// SetAutoState bật/tắt/tiếp tục auto (hoặc ép hủy nhường tay) cho nhiều acc.
func (m *Manager) SetAutoState(ids []int, mode string) int {
	updated := 0
	for _, id := range ids {
		switch mode {
		case "enable":
			_, found, err := m.store.MutateAccount(id, func(a *model.Account) {
				a.AutoEnabled = true
			})
			if found && err == nil {
				m.coord.ResumeAuto(id)
				m.SyncAccountConfig(id)
				if m.hub != nil && m.hub.IsConnected(id) {
					m.hub.SendSingleAction(id, model.NewAction("resume_auto"))
				}
				updated++
			}
		case "disable":
			_, found, err := m.store.MutateAccount(id, func(a *model.Account) {
				a.AutoEnabled = false
			})
			if found && err == nil {
				m.coord.PauseAuto(id)
				m.SyncAccountConfig(id)
				if m.hub != nil && m.hub.IsConnected(id) {
					m.hub.SendSingleAction(id, model.NewAction("pause_auto"))
				}
				updated++
			}
		case "resume":
			m.coord.ResumeAuto(id)
			_, _, _ = m.store.MutateAccount(id, func(a *model.Account) {
				a.AutoEnabled = true
			})
			m.SyncAccountConfig(id)
			if m.hub != nil && m.hub.IsConnected(id) {
				m.hub.SendSingleAction(id, model.NewAction("resume_auto"))
			}
			m.AddLog("ok", id, fmt.Sprintf("Acc #%d tiếp tục Auto (đã hủy nhường tay)", id))
			updated++
		case "goto_now":
			acc, ok := m.store.GetAccount(id)
			if ok && acc.Auto.TargetMapID >= 0 && m.hub != nil && m.hub.IsConnected(id) {
				m.coord.ResumeAuto(id)
				m.SyncAccountConfig(id)
				act := model.NewAction("goto_map")
				act.MapID = acc.Auto.TargetMapID
				m.hub.SendSingleAction(id, act)
				m.AddLog("info", id, fmt.Sprintf("Acc #%d ép di chuyển tới Map %d Khu %d", id, acc.Auto.TargetMapID, acc.Auto.TargetZoneID))
				updated++
			}
		}
	}
	m.notifyChanged()
	return updated
}

// RequestScan gửi lệnh quét nhân vật trong khu ngay lập tức tới 1 acc.
func (m *Manager) RequestScan(accountID int) bool {
	if m.hub == nil || !m.hub.IsConnected(accountID) {
		return false
	}
	return m.hub.SendSingleAction(accountID, model.NewAction("scan_now"))
}

// WindowOp thực hiện thao tác cửa sổ Win32: hide, show, focus, arrange, resize.
func (m *Manager) WindowOp(op string, ids []int, width, height int) int {
	settings := m.store.GetSettings()
	if width <= 0 {
		width = settings.WindowWidth
	}
	if height <= 0 {
		height = settings.WindowHeight
	}

	targetSet := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		targetSet[id] = struct{}{}
	}
	filterAll := len(ids) == 0

	m.mu.Lock()
	defer m.mu.Unlock()

	if op == "arrange" {
		hwnds := make([]uintptr, 0, len(m.runtimes))
		for _, acc := range m.store.ListAccounts() {
			if !filterAll {
				if _, ok := targetSet[acc.ID]; !ok {
					continue
				}
			}
			rt, ok := m.runtimes[acc.ID]
			if !ok || !rt.Running || rt.PID == 0 {
				continue
			}
			h := uintptr(rt.HWND)
			if h == 0 || !launcher.IsWindowValid(h) {
				h = launcher.FindAnyMainWindowByPID(rt.PID)
				rt.HWND = uint64(h)
			}
			if h != 0 {
				launcher.ShowAndRaiseWindow(h)
				rt.WindowVisible = true
				hwnds = append(hwnds, h)
			}
		}
		n := launcher.ArrangeGrid(hwnds, width, height)
		go m.notifyChanged()
		return n
	}

	count := 0
	for id, rt := range m.runtimes {
		if !filterAll {
			if _, ok := targetSet[id]; !ok {
				continue
			}
		}
		if !rt.Running || rt.PID == 0 {
			continue
		}
		h := uintptr(rt.HWND)
		if h == 0 || !launcher.IsWindowValid(h) {
			h = launcher.FindAnyMainWindowByPID(rt.PID)
			rt.HWND = uint64(h)
		}
		if h == 0 {
			continue
		}
		switch op {
		case "hide":
			if launcher.HideWindow(h) {
				rt.WindowVisible = false
				launcher.EmptyWorkingSet(rt.PID)
				count++
			}
		case "show":
			if launcher.ShowAndRaiseWindow(h) {
				rt.WindowVisible = true
				count++
			}
		case "focus":
			if launcher.FocusWindow(h) {
				rt.WindowVisible = true
				count++
			}
		case "resize":
			if launcher.ResizeWindow(h, width, height) {
				count++
			}
		}
	}
	go m.notifyChanged()
	return count
}

// RefreshWindowTitles cập nhật lại tiêu đề mọi tab game khi đổi chế độ Che TK.
func (m *Manager) RefreshWindowTitles() {
	settings := m.store.GetSettings()
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, acc := range m.store.ListAccounts() {
		rt, ok := m.runtimes[acc.ID]
		if !ok || !rt.Running || rt.HWND == 0 {
			continue
		}
		srv, _ := m.store.FindServer(acc.ServerID)
		title := launcher.BuildWindowTitle(acc, srv, settings.PrivacyMode)
		if strings.TrimSpace(title) != "" {
			launcher.SetWindowTitle(uintptr(rt.HWND), title)
		}
	}
}
