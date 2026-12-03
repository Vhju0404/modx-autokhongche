package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"auto-khong-che/internal/model"
)

func (a *App) handleAccountUpsert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		ID           int                        `json:"id"`
		Username     string                     `json:"username"`
		Password     string                     `json:"password"`
		ServerID     int                        `json:"serverId"`
		CustomServer string                     `json:"customServer"`
		UseProxy     bool                       `json:"useProxy"`
		Proxy        string                     `json:"proxy"`
		Note         string                     `json:"note"`
		AutoEnabled  *bool                      `json:"autoEnabled"`
		Auto         *model.AccountAutoSettings `json:"auto"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}

	acc := model.Account{
		ID:            req.ID,
		Username:      req.Username,
		Password:      req.Password,
		ServerID:      req.ServerID,
		CustomServer:  req.CustomServer,
		UseProxy:      req.UseProxy,
		Proxy:         req.Proxy,
		Note:          req.Note,
		WindowVisible: true,
		Auto:          model.DefaultAccountAutoSettings(),
	}
	if req.ID > 0 {
		if existing, ok := a.store.GetAccount(req.ID); ok {
			acc.Auto = existing.Auto.Clone()
			acc.AutoEnabled = existing.AutoEnabled
			acc.WindowVisible = existing.WindowVisible
		}
	}
	if req.AutoEnabled != nil {
		acc.AutoEnabled = *req.AutoEnabled
	}
	if req.Auto != nil {
		acc.Auto = req.Auto.Clone()
	}

	saved, err := a.store.UpsertAccount(acc)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if a.mgr != nil {
		a.mgr.EnsureAccountRuntime(saved)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "id": saved.ID})
}

func (a *App) handleAccountBulkImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		Text            string `json:"text"`
		DefaultServerID int    `json:"defaultServerId"`
		AutoEnabled     bool   `json:"autoEnabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	lines := strings.Split(strings.ReplaceAll(req.Text, "\r\n", "\n"), "\n")
	added := 0
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sep := "|"
		if !strings.Contains(line, "|") {
			if strings.Contains(line, "\t") {
				sep = "\t"
			} else if strings.Contains(line, ":") {
				sep = ":"
			}
		}
		parts := strings.Split(line, sep)
		if len(parts) < 2 {
			continue
		}
		user := strings.TrimSpace(parts[0])
		pass := strings.TrimSpace(parts[1])
		if user == "" || pass == "" {
			continue
		}
		srvID := req.DefaultServerID
		proxy := ""
		useProxy := false
		if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
			if parsed, err := strconv.Atoi(strings.TrimSpace(parts[2])); err == nil {
				if parsed >= 1 && parsed <= 30 {
					srvID = parsed - 1
				} else if parsed == 0 {
					srvID = 0
				}
			}
		}
		if len(parts) >= 4 && strings.TrimSpace(parts[3]) != "" {
			proxy = strings.TrimSpace(parts[3])
			useProxy = true
		}
		acc := model.Account{
			Username:      user,
			Password:      pass,
			ServerID:      srvID,
			UseProxy:      useProxy,
			Proxy:         proxy,
			AutoEnabled:   req.AutoEnabled,
			WindowVisible: true,
			Auto:          model.DefaultAccountAutoSettings(),
		}
		if saved, err := a.store.UpsertAccount(acc); err == nil {
			added++
			if a.mgr != nil {
				a.mgr.EnsureAccountRuntime(saved)
			}
		}
	}
	if a.mgr != nil && added > 0 {
		a.mgr.AddLog("ok", 0, fmt.Sprintf("Đã nhập nhanh %d tài khoản", added))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "added": added})
}

func (a *App) handleAccountDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		IDs []int `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	if a.mgr != nil {
		for _, id := range req.IDs {
			a.mgr.RemoveAccountRuntime(id)
		}
	}
	n, err := a.store.DeleteAccounts(req.IDs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.TriggerBroadcast()
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "removed": n})
}

func (a *App) handleAccountBulkAssign(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		IDs               []int `json:"ids"`
		TargetMapID       *int  `json:"targetMapId"`
		TargetZoneID      *int  `json:"targetZoneId"`
		AutoGoback        *bool `json:"autoGoback"`
		GobackOnDeath     *bool `json:"gobackOnDeath"`
		GobackOnReconnect *bool `json:"gobackOnReconnect"`
		ChaseMode         *bool `json:"chaseMode"`
		NormalDpsEnabled  *bool `json:"normalDpsEnabled"`
		UseSharedPins     *bool `json:"useSharedPins"`
		AutoEnabled       *bool `json:"autoEnabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	updated := 0
	for _, id := range req.IDs {
		_, found, err := a.store.MutateAccount(id, func(acc *model.Account) {
			if req.TargetMapID != nil {
				acc.Auto.TargetMapID = *req.TargetMapID
			}
			if req.TargetZoneID != nil {
				acc.Auto.TargetZoneID = *req.TargetZoneID
			}
			if req.AutoGoback != nil {
				acc.Auto.AutoGoback = *req.AutoGoback
			}
			if req.GobackOnDeath != nil {
				acc.Auto.GobackOnDeath = *req.GobackOnDeath
			}
			if req.GobackOnReconnect != nil {
				acc.Auto.GobackOnReconnect = *req.GobackOnReconnect
			}
			if req.ChaseMode != nil {
				acc.Auto.ChaseMode = *req.ChaseMode
			}
			if req.NormalDpsEnabled != nil {
				acc.Auto.NormalDpsEnabled = *req.NormalDpsEnabled
			}
			if req.UseSharedPins != nil {
				acc.Auto.UseSharedPins = *req.UseSharedPins
			}
			if req.AutoEnabled != nil {
				acc.AutoEnabled = *req.AutoEnabled
			}
		})
		if found && err == nil {
			updated++
			if a.mgr != nil {
				a.mgr.SyncAccountConfig(id)
			}
		}
	}
	if a.mgr != nil && updated > 0 {
		a.mgr.AddLog("ok", 0, fmt.Sprintf("Đã gán cấu hình combat cho %d acc", updated))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "updated": updated})
}

func (a *App) handleAccountStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		IDs []int `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, "chọn ít nhất 1 tài khoản")
		return
	}
	go func(ids []int) {
		if a.mgr != nil {
			a.mgr.StartAccounts(ids)
		}
	}(req.IDs)
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "queued": len(req.IDs)})
}

func (a *App) handleAccountStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		IDs []int `json:"ids"`
		All bool  `json:"all"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	n := 0
	if a.mgr != nil {
		if req.All {
			n = a.mgr.StopAll()
		} else {
			n = a.mgr.StopAccounts(req.IDs)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "stopped": n})
}

func (a *App) handleAccountAuto(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		IDs  []int  `json:"ids"`
		Mode string `json:"mode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON không hợp lệ")
		return
	}
	n := 0
	if a.mgr != nil {
		n = a.mgr.SetAutoState(req.IDs, req.Mode)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "updated": n})
}

func (a *App) handleAccountScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ POST")
		return
	}
	var req struct {
		AccountID int `json:"accountId"`
	}
	if err := decodeJSON(r, &req); err != nil || req.AccountID <= 0 {
		writeErr(w, http.StatusBadRequest, "thiếu accountId")
		return
	}
	sent := false
	if a.mgr != nil {
		sent = a.mgr.RequestScan(req.AccountID)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": sent, "sent": sent})
}
