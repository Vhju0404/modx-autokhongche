package model

import (
	"strings"
)

// TargetPin mục tiêu được ghim (theo CharID, Tên hoặc ClanID).
type TargetPin struct {
	CharID   int    `json:"charId"`
	CharName string `json:"charName"`
	ClanID   int    `json:"clanId"`
	Enabled  bool   `json:"enabled"`
	Priority int    `json:"priority"`
	Note     string `json:"note,omitempty"`
}

func (p *TargetPin) Normalize() {
	if p == nil {
		return
	}
	if p.CharID < 0 {
		p.CharID = -1
	}
	if p.ClanID < -1 {
		p.ClanID = -1
	}
	p.CharName = strings.TrimSpace(p.CharName)
	p.Note = strings.TrimSpace(p.Note)
	if p.Priority < 0 {
		p.Priority = 0
	}
}

func (p TargetPin) HasAnyMatcher() bool {
	return p.CharID > 0 || p.ClanID >= 0 || strings.TrimSpace(p.CharName) != ""
}

func (p TargetPin) DedupKey() string {
	if p.CharID > 0 {
		return "id:" + itoa(p.CharID)
	}
	if name := strings.ToLower(strings.TrimSpace(p.CharName)); name != "" {
		return "name:" + name
	}
	if p.ClanID >= 0 {
		return "clan:" + itoa(p.ClanID)
	}
	return ""
}

func NormalizePinList(raw []TargetPin) []TargetPin {
	out := make([]TargetPin, 0, len(raw))
	seen := make(map[string]int, len(raw))
	for _, p := range raw {
		p.Normalize()
		if !p.HasAnyMatcher() {
			continue
		}
		k := p.DedupKey()
		if idx, exists := seen[k]; exists {
			out[idx] = p
			continue
		}
		seen[k] = len(out)
		out = append(out, p)
	}
	return out
}

// AccountAutoSettings cấu hình Auto Khống Chế + Goback riêng cho từng tài khoản.
type AccountAutoSettings struct {
	TargetMapID       int         `json:"targetMapId"`
	TargetZoneID      int         `json:"targetZoneId"`
	AutoGoback        bool        `json:"autoGoback"`
	GobackOnDeath     bool        `json:"gobackOnDeath"`
	GobackOnReconnect bool        `json:"gobackOnReconnect"`
	ChaseMode         bool        `json:"chaseMode"`
	NormalDpsEnabled  bool        `json:"normalDpsEnabled"`
	UseSharedPins     bool        `json:"useSharedPins"`
	PinnedTargets     []TargetPin `json:"pinnedTargets"`
}

func DefaultAccountAutoSettings() AccountAutoSettings {
	return AccountAutoSettings{
		TargetMapID:       -1,
		TargetZoneID:      -1,
		AutoGoback:        true,
		GobackOnDeath:     true,
		GobackOnReconnect: true,
		ChaseMode:         false,
		NormalDpsEnabled:  true,
		UseSharedPins:     true,
		PinnedTargets:     []TargetPin{},
	}
}

func (s *AccountAutoSettings) Normalize() {
	if s.TargetMapID < -1 {
		s.TargetMapID = -1
	}
	if s.TargetZoneID < -1 {
		s.TargetZoneID = -1
	}
	if s.TargetZoneID > 200 {
		s.TargetZoneID = 200
	}
	s.PinnedTargets = NormalizePinList(s.PinnedTargets)
}

func (s AccountAutoSettings) Clone() AccountAutoSettings {
	cp := s
	cp.PinnedTargets = make([]TargetPin, len(s.PinnedTargets))
	copy(cp.PinnedTargets, s.PinnedTargets)
	return cp
}

// Account thông tin 1 tài khoản NRO trong QLTK.
type Account struct {
	ID            int                 `json:"id"`
	Username      string              `json:"username"`
	Password      string              `json:"password,omitempty"`
	PasswordEnc   string              `json:"password_enc,omitempty"`
	ServerID      int                 `json:"serverId"`
	CustomServer  string              `json:"customServer,omitempty"`
	UseProxy      bool                `json:"useProxy"`
	Proxy         string              `json:"proxy,omitempty"`
	Note          string              `json:"note,omitempty"`
	AutoEnabled   bool                `json:"autoEnabled"`
	WindowVisible bool                `json:"windowVisible"`
	Auto          AccountAutoSettings `json:"auto"`
}

func (a *Account) Normalize() {
	a.Username = strings.TrimSpace(a.Username)
	a.CustomServer = strings.TrimSpace(a.CustomServer)
	a.Proxy = strings.TrimSpace(a.Proxy)
	a.Note = strings.TrimSpace(a.Note)
	if a.ServerID < 0 {
		a.ServerID = 0
	}
	a.Auto.Normalize()
}

// ServerConfig thông tin máy chủ NRO.
type ServerConfig struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
}

// Settings cấu hình chung toàn cục của QLTK.
type Settings struct {
	UIPort              int         `json:"uiPort"`
	TCPPort             int         `json:"tcpPort"`
	ClientExePath       string      `json:"clientExePath"`
	WindowWidth         int         `json:"windowWidth"`
	WindowHeight        int         `json:"windowHeight"`
	LaunchGapMs         int         `json:"launchGapMs"`
	MaxConcurrentTabs   int         `json:"maxConcurrentTabs"`
	PrivacyMode         bool        `json:"privacyMode"`
	ManualYieldMs       int         `json:"manualYieldMs"`
	AutoScanIntervalMs  int         `json:"autoScanIntervalMs"`
	SharedPinnedTargets []TargetPin `json:"sharedPinnedTargets"`
}

func DefaultSettings() Settings {
	return Settings{
		UIPort:              20295,
		TCPPort:             20296,
		ClientExePath:       `client\AutoPro250.exe`,
		WindowWidth:         480,
		WindowHeight:        300,
		LaunchGapMs:         1200,
		MaxConcurrentTabs:   20,
		PrivacyMode:         false,
		ManualYieldMs:       3000,
		AutoScanIntervalMs:  0,
		SharedPinnedTargets: []TargetPin{},
	}
}

func (s *Settings) Normalize() {
	if s.UIPort < 1024 || s.UIPort > 65535 {
		s.UIPort = 20295
	}
	if s.TCPPort < 1024 || s.TCPPort > 65535 || s.TCPPort == s.UIPort {
		s.TCPPort = 20296
	}
	if strings.TrimSpace(s.ClientExePath) == "" {
		s.ClientExePath = `client\AutoPro250.exe`
	}
	if s.WindowWidth < 180 {
		s.WindowWidth = 480
	}
	if s.WindowHeight < 120 {
		s.WindowHeight = 300
	}
	if s.LaunchGapMs < 200 {
		s.LaunchGapMs = 1200
	}
	if s.MaxConcurrentTabs < 1 {
		s.MaxConcurrentTabs = 20
	}
	if s.ManualYieldMs < 500 {
		s.ManualYieldMs = 3000
	}
	s.SharedPinnedTargets = NormalizePinList(s.SharedPinnedTargets)
}

// AccountRuntime trạng thái live realtime của từng tài khoản (không lưu đĩa).
type AccountRuntime struct {
	AccountID        int               `json:"accountId"`
	Running          bool              `json:"running"`
	IPCConnected     bool              `json:"ipcConnected"`
	InGameConnected  bool              `json:"inGameConnected"`
	PID              uint32            `json:"pid"`
	HWND             uint64            `json:"hwnd"`
	WindowVisible    bool              `json:"windowVisible"`
	MemoryMB         int               `json:"memoryMb"`
	CharID           int               `json:"charId"`
	CharName         string            `json:"charName"`
	Planet           int               `json:"planet"`
	MapID            int               `json:"mapId"`
	ZoneID           int               `json:"zoneId"`
	HP               int64             `json:"hp"`
	MaxHP            int64             `json:"maxHp"`
	MP               int64             `json:"mp"`
	MeDead           bool              `json:"meDead"`
	CFlag            int               `json:"cFlag"`
	ControlMode      string            `json:"controlMode"`
	StatusBadge      string            `json:"statusBadge"`
	StatusText       string            `json:"statusText"`
	LastAction       string            `json:"lastAction"`
	LastError        string            `json:"lastError,omitempty"`
	NearbyCount      int               `json:"nearbyCount"`
	LastScanMapID    int               `json:"lastScanMapId"`
	LastScanZoneID   int               `json:"lastScanZoneId"`
	LastScanAtMs     int64             `json:"lastScanAtMs"`
	LastScanChars    []ScannedCharDTO  `json:"lastScanChars"`
	LastTickAtMs     int64             `json:"lastTickAtMs"`
}

// LogEntry bản ghi nhật ký sự kiện (Ring Buffer).
type LogEntry struct {
	Time      string `json:"time"`
	Level     string `json:"level"`
	AccountID int    `json:"accountId,omitempty"`
	Message   string `json:"message"`
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
