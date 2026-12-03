package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"time"
)

func (a *App) Handler(frontFS fs.FS) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(appIconBytes)
	})

	mux.HandleFunc("/api/snapshot", a.handleSnapshot)
	mux.HandleFunc("/api/events", a.handleSSE)
	mux.HandleFunc("/api/accounts/upsert", a.handleAccountUpsert)
	mux.HandleFunc("/api/accounts/bulk-import", a.handleAccountBulkImport)
	mux.HandleFunc("/api/accounts/delete", a.handleAccountDelete)
	mux.HandleFunc("/api/accounts/bulk-assign", a.handleAccountBulkAssign)
	mux.HandleFunc("/api/accounts/start", a.handleAccountStart)
	mux.HandleFunc("/api/accounts/stop", a.handleAccountStop)
	mux.HandleFunc("/api/accounts/auto", a.handleAccountAuto)
	mux.HandleFunc("/api/accounts/scan", a.handleAccountScan)
	mux.HandleFunc("/api/pins/add", a.handlePinAdd)
	mux.HandleFunc("/api/pins/remove", a.handlePinRemove)
	mux.HandleFunc("/api/pins/clear", a.handlePinClear)
	mux.HandleFunc("/api/windows", a.handleWindows)
	mux.HandleFunc("/api/settings", a.handleSettings)
	mux.HandleFunc("/api/servers", a.handleServers)
	mux.HandleFunc("/api/logs/clear", a.handleLogsClear)
	mux.HandleFunc("/api/shutdown", a.handleShutdown)

	fileServer := http.FileServer(http.FS(frontFS))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	}))
	return mux
}

func (a *App) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "chỉ hỗ trợ GET")
		return
	}
	writeJSON(w, http.StatusOK, a.BuildSnapshot())
}

func (a *App) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "không hỗ trợ SSE")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := a.subscribeSSE()
	defer a.unsubscribeSSE(ch)

	if initBytes, err := json.Marshal(a.BuildSnapshot()); err == nil {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", initBytes)
		flusher.Flush()
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.stopCh:
			return
		case payload, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func decodeJSON(r *http.Request, dst interface{}) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]interface{}{
		"ok":    false,
		"error": msg,
	})
}
