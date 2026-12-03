package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"auto-khong-che/internal/model"
)

func (a *App) handlePinAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		Scope     string          `json:"scope"`
		AccountID int             `json:"accountId"`
		Pin       model.TargetPin `json:"pin"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	req.Pin.Enabled = true
	req.Pin.Normalize()
	if !req.Pin.HasAnyMatcher() {
		writeErr(w, http.StatusBadRequest, "phải nhập ít nhất CharID, Tên hoặc ClanID")
		return
	}

	if req.Scope == "shared" {
		_, err := a.store.MutateSettings(func(cfg *model.Settings) {
			cfg.SharedPinnedTargets = append(cfg.SharedPinnedTargets, req.Pin)
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if a.mgr != nil {
			a.mgr.SyncAllAccountsConfig()
			a.mgr.AddLog("ok", 0, fmt.Sprintf("Đã ghim mục tiêu DÙNG CHUNG: %s", describePin(req.Pin)))
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		return
	}

	if req.AccountID <= 0 {
		writeErr(w, http.StatusBadRequest, "thiếu accountId để ghim riêng")
		return
	}
	_, found, err := a.store.MutateAccount(req.AccountID, func(acc *model.Account) {
		acc.Auto.PinnedTargets = append(acc.Auto.PinnedTargets, req.Pin)
	})
	if !found || err != nil {
		writeErr(w, http.StatusBadRequest, "không lưu được mục tiêu cho acc")
		return
	}
	if a.mgr != nil {
		a.mgr.SyncAccountConfig(req.AccountID)
		a.mgr.AddLog("ok", req.AccountID, fmt.Sprintf("Acc #%d ghim mục tiêu: %s", req.AccountID, describePin(req.Pin)))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) handlePinRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		Scope     string `json:"scope"`
		AccountID int    `json:"accountId"`
		Key       string `json:"key"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	filterOut := func(list []model.TargetPin) []model.TargetPin {
		out := make([]model.TargetPin, 0, len(list))
		for _, p := range list {
			if p.DedupKey() == req.Key {
				continue
			}
			out = append(out, p)
		}
		return out
	}

	if req.Scope == "shared" {
		_, _ = a.store.MutateSettings(func(cfg *model.Settings) {
			cfg.SharedPinnedTargets = filterOut(cfg.SharedPinnedTargets)
		})
		if a.mgr != nil {
			a.mgr.SyncAllAccountsConfig()
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		return
	}

	_, _, _ = a.store.MutateAccount(req.AccountID, func(acc *model.Account) {
		acc.Auto.PinnedTargets = filterOut(acc.Auto.PinnedTargets)
	})
	if a.mgr != nil {
		a.mgr.SyncAccountConfig(req.AccountID)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) handlePinClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		Scope     string `json:"scope"`
		AccountID int    `json:"accountId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	if req.Scope == "shared" {
		_, _ = a.store.MutateSettings(func(cfg *model.Settings) {
			cfg.SharedPinnedTargets = []model.TargetPin{}
		})
		if a.mgr != nil {
			a.mgr.SyncAllAccountsConfig()
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		return
	}
	_, _, _ = a.store.MutateAccount(req.AccountID, func(acc *model.Account) {
		acc.Auto.PinnedTargets = []model.TargetPin{}
	})
	if a.mgr != nil {
		a.mgr.SyncAccountConfig(req.AccountID)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) handleWindows(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		Op     string `json:"op"`
		IDs    []int  `json:"ids"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	if req.Op == "resize" && req.Width >= 180 && req.Height >= 120 {
		_, _ = a.store.MutateSettings(func(cfg *model.Settings) {
			cfg.WindowWidth = req.Width
			cfg.WindowHeight = req.Height
		})
	}
	n := 0
	if a.mgr != nil {
		n = a.mgr.WindowOp(req.Op, req.IDs, req.Width, req.Height)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "affected": n})
}

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req model.Settings
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	old := a.store.GetSettings()
	if req.SharedPinnedTargets == nil {
		req.SharedPinnedTargets = old.SharedPinnedTargets
	}
	saved, err := a.store.SaveSettings(req)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if a.mgr != nil {
		if old.PrivacyMode != saved.PrivacyMode {
			a.mgr.RefreshWindowTitles()
		}
		if old.WindowWidth != saved.WindowWidth || old.WindowHeight != saved.WindowHeight {
			a.mgr.WindowOp("resize", nil, saved.WindowWidth, saved.WindowHeight)
		}
		a.mgr.SyncAllAccountsConfig()
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "settings": saved})
}

func (a *App) handleServers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		Servers []model.ServerConfig `json:"servers"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	if err := a.store.SaveServers(req.Servers); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.TriggerBroadcast()
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) handleLogsClear(w http.ResponseWriter, r *http.Request) {
	if a.mgr != nil {
		a.mgr.ClearLogs()
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) handleShutdown(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
	if a.shutdownFn != nil {
		go func() {
			time.Sleep(80 * time.Millisecond)
			a.shutdownFn()
		}()
	}
}

func describePin(p model.TargetPin) string {
	parts := make([]string, 0, 3)
	if p.CharID > 0 {
		parts = append(parts, fmt.Sprintf("ID:%d", p.CharID))
	}
	if p.CharName != "" {
		parts = append(parts, p.CharName)
	}
	if p.ClanID >= 0 {
		parts = append(parts, fmt.Sprintf("Bang:%d", p.ClanID))
	}
	return strings.Join(parts, " · ")
}
