package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"auto-khong-che/internal/model"
)

func TestStorePersistenceAndEncryption(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New store error: %v", err)
	}
	if len(st.ListServers()) != 22 {
		t.Fatalf("expected 22 default servers, got %d", len(st.ListServers()))
	}

	acc := model.Account{
		Username:    "0202010604",
		Password:    "SuperSecretPass!99",
		ServerID:    6,
		AutoEnabled: true,
		Auto: model.AccountAutoSettings{
			TargetMapID:       85,
			TargetZoneID:      7,
			AutoGoback:        true,
			GobackOnDeath:     true,
			GobackOnReconnect: true,
			NormalDpsEnabled:  true,
			UseSharedPins:     true,
			PinnedTargets: []model.TargetPin{
				{CharID: 12345, CharName: "DichThu1", ClanID: -1, Enabled: true},
			},
		},
	}
	saved, err := st.UpsertAccount(acc)
	if err != nil || saved.ID != 1 {
		t.Fatalf("UpsertAccount failed: id=%d err=%v", saved.ID, err)
	}

	// Đảm bảo mật khẩu không lộ dạng plain text trên đĩa
	rawDisk, err := os.ReadFile(filepath.Join(dir, accountsFileName))
	if err != nil {
		t.Fatalf("read accounts.json: %v", err)
	}
	if strings.Contains(string(rawDisk), "SuperSecretPass!99") {
		t.Fatal("mật khẩu bị ghi trần ra accounts.json!")
	}

	// Lưu pin dùng chung
	_, err = st.MutateSettings(func(cfg *model.Settings) {
		cfg.SharedPinnedTargets = append(cfg.SharedPinnedTargets, model.TargetPin{
			CharID: -1, CharName: "", ClanID: 777, Enabled: true, Priority: 1,
		})
	})
	if err != nil {
		t.Fatalf("MutateSettings: %v", err)
	}

	// Mở lại Store mới từ đĩa và xác minh toàn bộ dữ liệu khớp 100%
	st2, err := New(dir)
	if err != nil {
		t.Fatalf("Reload store: %v", err)
	}
	got, ok := st2.GetAccount(1)
	if !ok {
		t.Fatal("không đọc lại được acc #1")
	}
	if got.Password != "SuperSecretPass!99" {
		t.Fatalf("giải mã mật khẩu sai: %q", got.Password)
	}
	if got.Auto.TargetMapID != 85 || got.Auto.TargetZoneID != 7 || !got.Auto.AutoGoback {
		t.Fatalf("mất cấu hình map/khu/goback: %+v", got.Auto)
	}
	if len(got.Auto.PinnedTargets) != 1 || got.Auto.PinnedTargets[0].CharID != 12345 {
		t.Fatalf("mất pin riêng acc: %+v", got.Auto.PinnedTargets)
	}
	if len(st2.GetSettings().SharedPinnedTargets) != 1 || st2.GetSettings().SharedPinnedTargets[0].ClanID != 777 {
		t.Fatalf("mất pin dùng chung: %+v", st2.GetSettings().SharedPinnedTargets)
	}
}
