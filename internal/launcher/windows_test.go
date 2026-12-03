//go:build windows

package launcher

import (
	"encoding/hex"
	"strings"
	"testing"

	"auto-khong-che/internal/model"
)

func TestBuildUnityArgsAndProxy(t *testing.T) {
	acc := model.Account{
		ID:       7,
		Username: "0202010604",
		Password: "pw123",
		ServerID: 6,
		UseProxy: true,
		Proxy:    "socks5:1.2.3.4:1080:u:p",
	}
	srv := model.ServerConfig{ID: 6, Name: "Vũ trụ 7", Host: "dragon7.teamobi.com", Port: 14445}
	args, title, err := BuildUnityArgs(LaunchSpec{
		Account:      acc,
		Server:       srv,
		HasServer:    true,
		IPCPort:      20296,
		WindowWidth:  480,
		WindowHeight: 300,
	})
	if err != nil {
		t.Fatalf("BuildUnityArgs error: %v", err)
	}
	if !strings.Contains(title, "0202010604") || !strings.Contains(title, "Vũ trụ 7") {
		t.Fatalf("title sai: %q", title)
	}
	if len(args) < 18 {
		t.Fatalf("thiếu tham số Unity: %v", args)
	}
	if args[0] != "480" || args[1] != "300" || args[5] != "0" {
		t.Fatalf("args[0..5] sai: %v", args[:6])
	}
	accDec, err := hex.DecodeString(args[9])
	if err != nil || string(accDec) != "7|0202010604|pw123|7" {
		t.Fatalf("payload acc hex sai: %q err=%v", string(accDec), err)
	}
	pxDec, err := hex.DecodeString(args[10])
	if err != nil || string(pxDec) != "socks5:1.2.3.4:1080:u:p" {
		t.Fatalf("payload proxy hex sai: %q err=%v", string(pxDec), err)
	}

	joined := strings.Join(args, " ")
	for _, want := range []string{"--kc-ipc 127.0.0.1:20296", "--kc-acc-id 7", "--kc-server dragon7.teamobi.com:14445"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("thiếu flag %q trong %q", want, joined)
		}
	}
}
