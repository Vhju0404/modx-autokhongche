package ipc

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"

	"auto-khong-che/internal/model"
)

func TestHubBidirectionalJSONLine(t *testing.T) {
	helloCh := make(chan model.HelloMsg, 1)
	scanCh := make(chan model.ScanResultMsg, 1)
	manualCh := make(chan model.ManualEventMsg, 1)

	hub, err := Start(0, Callbacks{
		OnHello:       func(m model.HelloMsg) { helloCh <- m },
		OnScanResult:  func(m model.ScanResultMsg) { scanCh <- m },
		OnManualEvent: func(m model.ManualEventMsg) { manualCh <- m },
	})
	if err != nil {
		t.Fatalf("Start hub: %v", err)
	}
	defer hub.Close()

	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", hub.Port()), 2*time.Second)
	if err != nil {
		t.Fatalf("Dial hub: %v", err)
	}
	defer conn.Close()

	// Client gửi HELLO
	_, _ = conn.Write([]byte(`{"type":"hello","accountId":7,"pid":4321,"charName":"Broly","client":"unity"}` + "\n"))
	select {
	case h := <-helloCh:
		if h.AccountID != 7 || h.CharName != "Broly" {
			t.Fatalf("hello sai: %+v", h)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout chờ hello")
	}

	// Host gửi sync_config xuống client
	ok := hub.SendSyncConfig(model.SyncConfigMsg{
		AccountID: 7, AutoEnabled: true, TargetMapID: 85, TargetZoneID: 3,
		AutoGoback: true, ControlMode: model.ControlAutoActive,
		Pins: []model.PinWireDTO{{CharID: 99, CharName: "Enemy", ClanID: -1, Enabled: true}},
	})
	if !ok {
		t.Fatal("SendSyncConfig trả false")
	}

	r := bufio.NewReader(conn)
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("đọc sync_config: %v", err)
	}
	var gotSync model.SyncConfigMsg
	if err := json.Unmarshal([]byte(line), &gotSync); err != nil || gotSync.TargetMapID != 85 || len(gotSync.Pins) != 1 {
		t.Fatalf("sync_config sai: %q err=%v", line, err)
	}

	// Client gửi scan_result & manual_event
	_, _ = conn.Write([]byte(`{"type":"scan_result","accountId":7,"mapId":85,"zoneId":3,"chars":[{"charId":99,"name":"Enemy","clanId":12,"hp":50000}]}` + "\n"))
	_, _ = conn.Write([]byte(`{"type":"manual_event","accountId":7,"kind":"map_change","newMapId":5,"detail":"waypoint"}` + "\n"))

	select {
	case s := <-scanCh:
		if len(s.Chars) != 1 || s.Chars[0].CharID != 99 {
			t.Fatalf("scan_result sai: %+v", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout chờ scan_result")
	}
	select {
	case m := <-manualCh:
		if m.Kind != "map_change" || m.NewMapID != 5 {
			t.Fatalf("manual_event sai: %+v", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout chờ manual_event")
	}
}
