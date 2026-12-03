package model

// Hằng số chế độ điều khiển (khớp 1-1 với KcIpcCommandExecutor.cs bên Unity).
const (
	ControlAutoActive        = "AutoActive"
	ControlManualYield       = "ManualYield"
	ControlManualMapOverride = "ManualMapOverride"
)

// Hằng số sự kiện thao tác tay từ Unity.
const (
	ManualEventHotkey    = "hotkey"
	ManualEventMove      = "move"
	ManualEventMapChange = "map_change"
)

// InboundEnvelope dùng để nhận diện trường type của gói JSON-line từ Unity.
type InboundEnvelope struct {
	Type      string `json:"type"`
	AccountID int    `json:"accountId"`
}

// HelloMsg gói bắt tay đầu tiên từ AutoPro250.exe.
type HelloMsg struct {
	Type      string `json:"type"`
	AccountID int    `json:"accountId"`
	PID       int    `json:"pid"`
	CharName  string `json:"charName"`
	Client    string `json:"client"`
}

// SelfCharDTO trạng thái nhân vật chính từ KcStateMsg.
type SelfCharDTO struct {
	CharID    int    `json:"charId"`
	Name      string `json:"name"`
	Planet    int    `json:"planet"`
	MapID     int    `json:"mapId"`
	ZoneID    int    `json:"zoneId"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	HP        int64  `json:"hp"`
	MaxHP     int64  `json:"maxHp"`
	MP        int64  `json:"mp"`
	MeDead    bool   `json:"meDead"`
	Status    int    `json:"status"`
	CFlag     int    `json:"cFlag"`
	CTypePk   int    `json:"cTypePk"`
	MobHold   bool   `json:"mobHold"`
	IsLockKey bool   `json:"isLockKey"`
	CanRide   bool   `json:"canRide"`
}

// SkillDTO trạng thái kỹ năng hiện tại trên thanh keySkill.
type SkillDTO struct {
	Index        int   `json:"index"`
	TemplateType int   `json:"templateType"`
	SkillKind    int   `json:"skillKind"`
	Dx           int   `json:"dx"`
	CoolDown     int   `json:"coolDown"`
	LastUseMs    int64 `json:"lastUseMs"`
	CanNotUse    bool  `json:"canNotUse"`
	MpCost       int64 `json:"mpCost"`
}

// ScannedCharDTO thông tin 1 nhân vật trong khu (dùng cho state và scan_result).
type ScannedCharDTO struct {
	CharID             int    `json:"charId"`
	Name               string `json:"name"`
	ClanID             int    `json:"clanId"`
	Planet             int    `json:"planet"`
	X                  int    `json:"x"`
	Y                  int    `json:"y"`
	HP                 int64  `json:"hp"`
	MaxHP              int64  `json:"maxHp"`
	Status             int    `json:"status"`
	CFlag              int    `json:"cFlag"`
	CTypePk            int    `json:"cTypePk"`
	MonkeyEndTimeMs    int64  `json:"monkeyEndTimeMs"`
	IsVisible          bool   `json:"isVisible"`
	RideBlockCount     int    `json:"rideBlockCount"`
	HasStatusEff1      bool   `json:"hasStatusEff1"`
	StatusEffectEnd1Ms int64  `json:"statusEffectEnd1Ms"`
	HasStatusEff2      bool   `json:"hasStatusEff2"`
	StatusEffectEnd2Ms int64  `json:"statusEffectEnd2Ms"`
	HoldEffID          int    `json:"holdEffId"`
	IsBoss             bool   `json:"isBoss"`
	IsPet              bool   `json:"isPet"`
}

// StateMsg snapshot gửi từ Unity mỗi 120ms.
type StateMsg struct {
	Type         string           `json:"type"`
	AccountID    int              `json:"accountId"`
	NowMs        int64            `json:"nowMs"`
	Connected    bool             `json:"connected"`
	IsMapLoading bool             `json:"isMapLoading"`
	Me           SelfCharDTO      `json:"me"`
	Skills       []SkillDTO       `json:"skills"`
	Chars        []ScannedCharDTO `json:"chars"`
}

// ScanResultMsg kết quả quét khu tức thì từ Unity.
type ScanResultMsg struct {
	Type      string           `json:"type"`
	AccountID int              `json:"accountId"`
	MapID     int              `json:"mapId"`
	ZoneID    int              `json:"zoneId"`
	Chars     []ScannedCharDTO `json:"chars"`
}

// ManualEventMsg sự kiện người dùng thao tác tay trong cửa sổ game.
type ManualEventMsg struct {
	Type      string `json:"type"`
	AccountID int    `json:"accountId"`
	Kind      string `json:"kind"`
	NewMapID  int    `json:"newMapId"`
	Detail    string `json:"detail"`
}

// PinWireDTO định dạng pin gửi xuống Unity JsonUtility.
type PinWireDTO struct {
	CharID   int    `json:"charId"`
	CharName string `json:"charName"`
	ClanID   int    `json:"clanId"`
	Enabled  bool   `json:"enabled"`
	Priority int    `json:"priority"`
}

// SyncConfigMsg đồng bộ cấu hình Auto & danh sách ghim xuống Unity.
type SyncConfigMsg struct {
	Type         string       `json:"type"`
	AccountID    int          `json:"accountId"`
	AutoEnabled  bool         `json:"autoEnabled"`
	TargetMapID  int          `json:"targetMapId"`
	TargetZoneID int          `json:"targetZoneId"`
	AutoGoback   bool         `json:"autoGoback"`
	ChaseMode    bool         `json:"chaseMode"`
	ControlMode  string       `json:"controlMode"`
	Pins         []PinWireDTO `json:"pins"`
}

// ActionItem lệnh cụ thể gửi xuống Unity KcIpcCommandExecutor.
type ActionItem struct {
	Kind         string `json:"kind"`
	TargetCharID int    `json:"targetCharId"`
	SkillType    int    `json:"skillType"`
	SkillIndex   int    `json:"skillIndex"`
	MapID        int    `json:"mapId"`
	ZoneID       int    `json:"zoneId"`
	X            int    `json:"x"`
	Y            int    `json:"y"`
	Flag         int    `json:"flag"`
}

func NewAction(kind string) ActionItem {
	return ActionItem{
		Kind:         kind,
		TargetCharID: -1,
		SkillType:    -1,
		SkillIndex:   -1,
		MapID:        -1,
		ZoneID:       -1,
		Flag:         -1,
	}
}

// CmdBatchMsg gói lệnh thực thi gửi xuống Unity.
type CmdBatchMsg struct {
	Type      string       `json:"type"`
	AccountID int          `json:"accountId"`
	Actions   []ActionItem `json:"actions"`
}
