package auto

import (
	"math"
	"strings"

	"auto-khong-che/internal/model"
)

const (
	DefaultManualYieldMs  = 3000
	DeadActionThrottleMs  = int64(1000)
	GotoMapThrottleMs     = int64(1500)
	ChangeZoneThrottleMs  = int64(1000)
	MaxValidZoneID        = 200
	MaxZoneChangeAttempts = 3
	ZoneAttemptCooldownMs = int64(30000)
)

// GobackActionKind hành động điều hướng Goback.
type GobackActionKind string

const (
	GobackNone               GobackActionKind = "none"
	GobackSuppressedByManual GobackActionKind = "suppressed_by_manual"
	GobackGoHome             GobackActionKind = "go_home"
	GobackGotoMap            GobackActionKind = "goto_map"
	GobackChangeZone         GobackActionKind = "change_zone"
)

// GobackDecision kết quả quyết định từ GobackController.
type GobackDecision struct {
	Kind        GobackActionKind
	Trigger     string
	ControlMode string
	MapID       int
	ZoneID      int
	Reason      string
}

// ManualControlState trạng thái nhường thao tác tay cho 1 phiên tài khoản.
type ManualControlState struct {
	Mode              string
	LastEventKind     string
	LastManualEventMs int64
	YieldUntilMs      int64
	OverrideMapID     int
	LastDetail        string
}

func NewManualControlState() ManualControlState {
	return ManualControlState{
		Mode:          model.ControlAutoActive,
		OverrideMapID: -1,
	}
}

func (m *ManualControlState) ApplyManualEvent(kind string, nowMs int64, yieldMs int, newMapID int, detail string) {
	normKind := strings.ToLower(strings.TrimSpace(kind))
	m.LastEventKind = normKind
	m.LastManualEventMs = nowMs
	m.LastDetail = strings.TrimSpace(detail)

	if normKind == model.ManualEventMapChange || normKind == "mapchange" {
		m.Mode = model.ControlManualMapOverride
		m.OverrideMapID = newMapID
		m.YieldUntilMs = 0
		return
	}
	if m.Mode != model.ControlManualMapOverride {
		m.Mode = model.ControlManualYield
		if yieldMs <= 0 {
			m.YieldUntilMs = math.MaxInt64
		} else {
			m.YieldUntilMs = nowMs + int64(yieldMs)
		}
	}
}

func (m *ManualControlState) Refresh(nowMs int64) string {
	if m.Mode == model.ControlManualYield && nowMs >= m.YieldUntilMs {
		m.Mode = model.ControlAutoActive
		m.YieldUntilMs = 0
	}
	return m.Mode
}

func (m *ManualControlState) ResumeAuto() {
	m.Mode = model.ControlAutoActive
	m.YieldUntilMs = 0
	m.OverrideMapID = -1
}

func (m *ManualControlState) ResetOnTargetReassigned() {
	m.ResumeAuto()
	m.LastEventKind = ""
	m.LastDetail = ""
}

// GobackController điều khiển quay về map/khu chỉ định và tôn trọng nhường thao tác tay.
type GobackController struct {
	Manual                   ManualControlState
	PendingInitialNavigation bool
	ReconnectedPendingReturn bool
	LastActionMs             int64

	lastActionKind   GobackActionKind
	zoneAttemptMapID int
	zoneAttemptZone  int
	zoneAttemptCount int
	zoneExhaustedMs  int64
}

func NewGobackController() *GobackController {
	return &GobackController{
		Manual:           NewManualControlState(),
		lastActionKind:   GobackNone,
		zoneAttemptMapID: -1,
		zoneAttemptZone:  -1,
		zoneExhaustedMs:  -1,
	}
}

func (g *GobackController) ResetClockTracking() {
	g.lastActionKind = GobackNone
	g.LastActionMs = 0
	g.zoneExhaustedMs = -1
}

func (g *GobackController) NotifyTargetAssigned(targetMapID, _ int) {
	g.Manual.ResetOnTargetReassigned()
	g.PendingInitialNavigation = targetMapID >= 0
	g.ReconnectedPendingReturn = false
	g.resetZoneAttempts()
}

func (g *GobackController) NotifyExplicitReenable(autoGoback bool, targetMapID, _ int) {
	g.Manual.ResumeAuto()
	g.PendingInitialNavigation = targetMapID >= 0
	g.ReconnectedPendingReturn = autoGoback && targetMapID >= 0 && g.ReconnectedPendingReturn
	g.resetZoneAttempts()
}

func (g *GobackController) ApplyManualEvent(kind string, nowMs int64, yieldMs int, newMapID int, detail string) {
	g.Manual.ApplyManualEvent(kind, nowMs, yieldMs, newMapID, detail)
	normKind := strings.ToLower(strings.TrimSpace(kind))
	if normKind == model.ManualEventMapChange || normKind == "mapchange" {
		g.PendingInitialNavigation = false
		g.ReconnectedPendingReturn = false
		g.resetZoneAttempts()
	}
}

// GobackTickInput đầu vào đánh giá Goback.
type GobackTickInput struct {
	NowMs        int64
	Connected    bool
	Reconnected  bool
	IsMapLoading bool
	Me           model.SelfCharDTO
	Settings     model.AccountAutoSettings
}

func (g *GobackController) Evaluate(in GobackTickInput) GobackDecision {
	mode := g.Manual.Refresh(in.NowMs)
	if mode == model.ControlManualMapOverride {
		return GobackDecision{Kind: GobackSuppressedByManual, ControlMode: mode, MapID: -1, ZoneID: -1, Reason: "manual_map_override"}
	}
	if mode == model.ControlManualYield {
		return GobackDecision{Kind: GobackSuppressedByManual, ControlMode: mode, MapID: -1, ZoneID: -1, Reason: "manual_yield"}
	}

	if in.Reconnected && in.Settings.AutoGoback && in.Settings.GobackOnReconnect && in.Settings.TargetMapID >= 0 {
		g.ReconnectedPendingReturn = true
	}
	if !in.Connected {
		g.resetZoneAttempts()
		return GobackDecision{Kind: GobackNone, ControlMode: mode, MapID: -1, ZoneID: -1, Reason: "disconnected"}
	}
	if in.IsMapLoading {
		return GobackDecision{Kind: GobackNone, ControlMode: mode, MapID: -1, ZoneID: -1, Reason: "map_loading"}
	}
	if in.Settings.TargetMapID < 0 {
		g.PendingInitialNavigation = false
		g.ReconnectedPendingReturn = false
		g.resetZoneAttempts()
		return GobackDecision{Kind: GobackNone, ControlMode: mode, MapID: -1, ZoneID: -1, Reason: "no_target_map"}
	}

	effMapID := NormalizeTargetMapID(in.Settings.TargetMapID, in.Me.Planet)
	targetZone := in.Settings.TargetZoneID
	atMap := in.Me.MapID == effMapID
	atZone := targetZone < 0 || in.Me.ZoneID == targetZone

	if atMap && atZone && !in.Me.MeDead {
		g.PendingInitialNavigation = false
		g.ReconnectedPendingReturn = false
		g.resetZoneAttempts()
		return GobackDecision{Kind: GobackNone, ControlMode: mode, MapID: effMapID, ZoneID: targetZone, Reason: "at_target"}
	}
	if atMap && !in.Me.MeDead && targetZone > MaxValidZoneID {
		g.PendingInitialNavigation = false
		g.ReconnectedPendingReturn = false
		g.resetZoneAttempts()
		return GobackDecision{Kind: GobackNone, ControlMode: mode, MapID: effMapID, ZoneID: targetZone, Reason: "invalid_target_zone"}
	}

	shouldNav := g.PendingInitialNavigation || g.ReconnectedPendingReturn || in.Settings.AutoGoback
	if !shouldNav {
		return GobackDecision{Kind: GobackNone, ControlMode: mode, MapID: effMapID, ZoneID: targetZone, Reason: "goback_disabled"}
	}

	if in.Me.MeDead {
		if in.Settings.AutoGoback && in.Settings.GobackOnDeath {
			if g.isThrottled(GobackGoHome, in.NowMs, DeadActionThrottleMs) {
				return GobackDecision{Kind: GobackNone, Trigger: "dead", ControlMode: mode, MapID: -1, ZoneID: -1, Reason: "go_home_throttled"}
			}
			g.stamp(GobackGoHome, in.NowMs)
			return GobackDecision{Kind: GobackGoHome, Trigger: "dead", ControlMode: mode, MapID: -1, ZoneID: -1, Reason: "dead_go_home"}
		}
		return GobackDecision{Kind: GobackNone, ControlMode: mode, MapID: -1, ZoneID: -1, Reason: "dead_goback_disabled"}
	}

	if !atMap {
		g.resetZoneAttempts()
		trig := "wrong_map"
		if g.ReconnectedPendingReturn {
			trig = "reconnected"
		} else if IsHomeOrVillageMap(in.Me.MapID, in.Me.Planet) && in.Settings.AutoGoback {
			trig = "village_return"
		} else if g.PendingInitialNavigation {
			trig = "initial_nav"
		}
		if g.isThrottled(GobackGotoMap, in.NowMs, GotoMapThrottleMs) {
			return GobackDecision{Kind: GobackNone, Trigger: trig, ControlMode: mode, MapID: effMapID, ZoneID: -1, Reason: "goto_map_throttled"}
		}
		g.stamp(GobackGotoMap, in.NowMs)
		return GobackDecision{Kind: GobackGotoMap, Trigger: trig, ControlMode: mode, MapID: effMapID, ZoneID: -1, Reason: "goto_map_" + trig}
	}

	zTrig := "wrong_zone"
	if g.ReconnectedPendingReturn {
		zTrig = "reconnected"
	} else if g.PendingInitialNavigation {
		zTrig = "initial_nav"
	}
	if g.zoneAttemptMapID != effMapID || g.zoneAttemptZone != targetZone {
		g.zoneAttemptMapID = effMapID
		g.zoneAttemptZone = targetZone
		g.zoneAttemptCount = 0
		g.zoneExhaustedMs = -1
	}
	if g.isThrottled(GobackChangeZone, in.NowMs, ChangeZoneThrottleMs) {
		return GobackDecision{Kind: GobackNone, Trigger: zTrig, ControlMode: mode, MapID: effMapID, ZoneID: targetZone, Reason: "change_zone_throttled"}
	}
	if g.zoneAttemptCount >= MaxZoneChangeAttempts {
		if g.zoneExhaustedMs < 0 {
			g.zoneExhaustedMs = in.NowMs
		}
		if in.NowMs-g.zoneExhaustedMs < ZoneAttemptCooldownMs {
			g.PendingInitialNavigation = false
			g.ReconnectedPendingReturn = false
			return GobackDecision{Kind: GobackNone, Trigger: zTrig, ControlMode: mode, MapID: effMapID, ZoneID: targetZone, Reason: "change_zone_exhausted"}
		}
		g.zoneAttemptCount = 0
		g.zoneExhaustedMs = -1
	}
	g.zoneAttemptCount++
	g.stamp(GobackChangeZone, in.NowMs)
	return GobackDecision{Kind: GobackChangeZone, Trigger: zTrig, ControlMode: mode, MapID: effMapID, ZoneID: targetZone, Reason: "change_zone_" + zTrig}
}

func NormalizeTargetMapID(targetMapID, planet int) int {
	if targetMapID == 21 || targetMapID == 22 || targetMapID == 23 {
		return planet + 21
	}
	return targetMapID
}

func IsHomeOrVillageMap(mapID, planet int) bool {
	return mapID == planet+21 || mapID == planet*7
}

func (g *GobackController) isThrottled(kind GobackActionKind, nowMs, cooldownMs int64) bool {
	if g.lastActionKind != kind || g.LastActionMs <= 0 {
		return false
	}
	diff := nowMs - g.LastActionMs
	if diff < 0 {
		g.ResetClockTracking()
		return false
	}
	return diff < cooldownMs
}

func (g *GobackController) stamp(kind GobackActionKind, nowMs int64) {
	g.lastActionKind = kind
	g.LastActionMs = nowMs
}

func (g *GobackController) resetZoneAttempts() {
	g.zoneAttemptMapID = -1
	g.zoneAttemptZone = -1
	g.zoneAttemptCount = 0
	g.zoneExhaustedMs = -1
}
