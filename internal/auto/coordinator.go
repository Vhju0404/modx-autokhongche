package auto

import (
	"fmt"
	"math"
	"sync"
	"time"

	"auto-khong-che/internal/model"
)

// TickOutput kết quả sau mỗi nhịp xử lý state từ client Unity.
type TickOutput struct {
	AccountID      int
	ControlMode    string
	GobackDecision GobackDecision
	CombatDecision CombatDecision
	Actions        []model.ActionItem
	TransitionLog  string
}

type accountSession struct {
	mu                     sync.Mutex
	accountID              int
	autoEnabled            bool
	settings               model.AccountAutoSettings
	sharedPins             []model.TargetPin
	goback                 *GobackController
	combat                 CombatRuntimeState
	wasConnected           bool
	hasSeenConnected       bool
	lastTickClientMs       int64
	hasLastTickClient      bool
	lastTickHostMs         int64
	manualYieldHostEndMs   int64
	hasManualYieldHostEnd  bool
	pendingYieldHostAnchor bool
	lastStatusSummary      string
}

func newAccountSession(accountID int) *accountSession {
	return &accountSession{
		accountID: accountID,
		settings:  model.DefaultAccountAutoSettings(),
		goback:    NewGobackController(),
	}
}

// Coordinator quản lý toàn bộ phiên Auto Khống Chế đa tài khoản (thread-safe).
type Coordinator struct {
	mu       sync.RWMutex
	sessions map[int]*accountSession
	nowFn    func() int64
}

func NewCoordinator() *Coordinator {
	return &Coordinator{
		sessions: make(map[int]*accountSession),
		nowFn:    func() int64 { return time.Now().UnixMilli() },
	}
}

func NewCoordinatorWithClock(nowFn func() int64) *Coordinator {
	c := NewCoordinator()
	if nowFn != nil {
		c.nowFn = nowFn
	}
	return c
}

func (c *Coordinator) getOrCreate(accountID int) *accountSession {
	c.mu.RLock()
	s, ok := c.sessions[accountID]
	c.mu.RUnlock()
	if ok {
		return s
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok = c.sessions[accountID]; ok {
		return s
	}
	s = newAccountSession(accountID)
	c.sessions[accountID] = s
	return s
}

func (c *Coordinator) RemoveSession(accountID int) {
	c.mu.Lock()
	delete(c.sessions, accountID)
	c.mu.Unlock()
}

func (c *Coordinator) OnClientHello(accountID int) {
	if accountID <= 0 {
		return
	}
	s := c.getOrCreate(accountID)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hasLastTickClient = false
	s.lastTickClientMs = 0
	s.lastTickHostMs = 0
	s.combat.Reset()
	s.goback.ResetClockTracking()
	if s.goback.Manual.Mode == model.ControlManualYield && s.hasManualYieldHostEnd {
		s.pendingYieldHostAnchor = true
	}
}

func (c *Coordinator) UpdateConfig(
	accountID int,
	settings model.AccountAutoSettings,
	sharedPins []model.TargetPin,
	autoEnabled bool,
) {
	if accountID <= 0 {
		return
	}
	norm := settings.Clone()
	norm.Normalize()
	normShared := model.NormalizePinList(sharedPins)

	s := c.getOrCreate(accountID)
	s.mu.Lock()
	defer s.mu.Unlock()

	targetChanged := s.settings.TargetMapID != norm.TargetMapID || s.settings.TargetZoneID != norm.TargetZoneID
	reenabledAuto := !s.autoEnabled && autoEnabled
	reenabledGoback := !s.settings.AutoGoback && norm.AutoGoback

	s.settings = norm
	s.sharedPins = normShared
	s.autoEnabled = autoEnabled

	if targetChanged {
		s.goback.NotifyTargetAssigned(norm.TargetMapID, norm.TargetZoneID)
	} else if reenabledAuto || reenabledGoback {
		s.goback.NotifyExplicitReenable(norm.AutoGoback, norm.TargetMapID, norm.TargetZoneID)
	}
	if s.goback.Manual.Mode != model.ControlManualYield {
		s.clearYieldHostTrackingLocked()
	}
}

func (c *Coordinator) ResumeAuto(accountID int) {
	if accountID <= 0 {
		return
	}
	s := c.getOrCreate(accountID)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoEnabled = true
	s.goback.NotifyExplicitReenable(s.settings.AutoGoback, s.settings.TargetMapID, s.settings.TargetZoneID)
	s.clearYieldHostTrackingLocked()
}

func (c *Coordinator) PauseAuto(accountID int) {
	if accountID <= 0 {
		return
	}
	s := c.getOrCreate(accountID)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoEnabled = false
}

func (c *Coordinator) OnManualEvent(evt model.ManualEventMsg, yieldMs int) string {
	if evt.AccountID <= 0 {
		return model.ControlAutoActive
	}
	if yieldMs <= 0 {
		yieldMs = DefaultManualYieldMs
	}
	s := c.getOrCreate(evt.AccountID)
	s.mu.Lock()
	defer s.mu.Unlock()

	hostNow := c.nowFn()
	if evt.Kind == model.ManualEventMapChange || s.goback.Manual.Mode == model.ControlManualMapOverride {
		if evt.Kind == model.ManualEventMapChange {
			s.clearYieldHostTrackingLocked()
		}
		s.goback.ApplyManualEvent(evt.Kind, hostNow, yieldMs, evt.NewMapID, evt.Detail)
		return s.goback.Manual.Mode
	}

	s.hasManualYieldHostEnd = true
	s.manualYieldHostEndMs = hostNow + int64(yieldMs)
	if s.hasLastTickClient && s.lastTickHostMs > 0 {
		delta := hostNow - s.lastTickHostMs
		if delta < 0 {
			delta = 0
		}
		estClientNow := s.lastTickClientMs + delta
		s.pendingYieldHostAnchor = false
		s.goback.ApplyManualEvent(evt.Kind, estClientNow, yieldMs, evt.NewMapID, evt.Detail)
	} else {
		s.pendingYieldHostAnchor = true
		s.goback.ApplyManualEvent(evt.Kind, hostNow, yieldMs, evt.NewMapID, evt.Detail)
	}
	return s.goback.Manual.Mode
}

func (c *Coordinator) OnTickState(state model.StateMsg) TickOutput {
	s := c.getOrCreate(state.AccountID)
	s.mu.Lock()
	defer s.mu.Unlock()

	hostNow := c.nowFn()
	tickNow := state.NowMs
	if tickNow <= 0 {
		tickNow = hostNow
	}

	if s.goback.Manual.Mode == model.ControlManualYield && s.hasManualYieldHostEnd {
		if hostNow >= s.manualYieldHostEndMs {
			s.goback.Manual.ResumeAuto()
			s.clearYieldHostTrackingLocked()
		} else if s.pendingYieldHostAnchor {
			rem := s.manualYieldHostEndMs - hostNow
			if rem > 0 {
				s.goback.Manual.YieldUntilMs = tickNow + rem
			} else {
				s.goback.Manual.ResumeAuto()
				s.clearYieldHostTrackingLocked()
			}
			s.pendingYieldHostAnchor = false
		}
	}

	if s.hasLastTickClient && tickNow < s.lastTickClientMs {
		s.goback.ResetClockTracking()
		s.combat.Reset()
	}
	s.lastTickClientMs = tickNow
	s.hasLastTickClient = true
	s.lastTickHostMs = hostNow

	reconnected := false
	if state.Connected {
		if s.hasSeenConnected && !s.wasConnected {
			reconnected = true
		}
		s.hasSeenConnected = true
		s.wasConnected = true
	} else {
		s.wasConnected = false
	}

	mode := s.goback.Manual.Refresh(tickNow)
	if mode != model.ControlManualYield {
		s.clearYieldHostTrackingLocked()
	}

	if !s.autoEnabled {
		return TickOutput{
			AccountID:   state.AccountID,
			ControlMode: mode,
			GobackDecision: GobackDecision{
				Kind:        GobackNone,
				ControlMode: mode,
				MapID:       -1,
				ZoneID:      -1,
				Reason:      "auto_disabled",
			},
			CombatDecision: CombatDecision{Kind: CombatNone, Reason: "auto_disabled"},
		}
	}

	gb := s.goback.Evaluate(GobackTickInput{
		NowMs:        tickNow,
		Connected:    state.Connected,
		Reconnected:  reconnected,
		IsMapLoading: state.IsMapLoading,
		Me:           state.Me,
		Settings:     s.settings,
	})
	mode = gb.ControlMode

	actions := make([]model.ActionItem, 0, 2)
	var cb CombatDecision

	switch gb.Kind {
	case GobackGoHome:
		act := model.NewAction("go_home")
		actions = append(actions, act)
		cb = CombatDecision{Kind: CombatIdle, Reason: "goback_go_home"}
	case GobackGotoMap:
		act := model.NewAction("goto_map")
		act.MapID = gb.MapID
		actions = append(actions, act)
		cb = CombatDecision{Kind: CombatIdle, Reason: "goback_goto_map"}
	case GobackChangeZone:
		act := model.NewAction("change_zone")
		act.ZoneID = gb.ZoneID
		actions = append(actions, act)
		cb = CombatDecision{Kind: CombatIdle, Reason: "goback_change_zone"}
	case GobackSuppressedByManual:
		cb = CombatDecision{Kind: CombatYielded, Reason: gb.Reason}
	default:
		cb = EvaluateCombat(CombatTickInput{
			NowMs:        tickNow,
			Connected:    state.Connected,
			IsMapLoading: state.IsMapLoading,
			ControlMode:  mode,
			Me:           state.Me,
			Skills:       state.Skills,
			NearbyChars:  state.Chars,
			Settings:     s.settings,
			SharedPins:   s.sharedPins,
			Runtime:      &s.combat,
		})
		if act, ok := combatDecisionToAction(cb); ok {
			actions = append(actions, act)
		}
	}

	summary := fmt.Sprintf("%s|%s|%s", mode, gb.Reason, cb.Reason)
	transLog := ""
	if summary != s.lastStatusSummary {
		s.lastStatusSummary = summary
		transLog = summary
	}
	return TickOutput{
		AccountID:      state.AccountID,
		ControlMode:    mode,
		GobackDecision: gb,
		CombatDecision: cb,
		Actions:        actions,
		TransitionLog:  transLog,
	}
}

func (c *Coordinator) BuildSyncConfig(accountID int) model.SyncConfigMsg {
	s := c.getOrCreate(accountID)
	s.mu.Lock()
	defer s.mu.Unlock()

	merged := MergePins(s.settings, s.sharedPins)
	wirePins := make([]model.PinWireDTO, len(merged))
	for i, p := range merged {
		charID := p.CharID
		if charID <= 0 {
			charID = -1
		}
		clanID := p.ClanID
		if clanID < 0 {
			clanID = -1
		}
		wirePins[i] = model.PinWireDTO{
			CharID:   charID,
			CharName: p.CharName,
			ClanID:   clanID,
			Enabled:  p.Enabled,
			Priority: p.Priority,
		}
	}

	mode := s.goback.Manual.Mode
	if mode == "" {
		mode = model.ControlAutoActive
	}
	return model.SyncConfigMsg{
		Type:         "sync_config",
		AccountID:    accountID,
		AutoEnabled:  s.autoEnabled,
		TargetMapID:  s.settings.TargetMapID,
		TargetZoneID: s.settings.TargetZoneID,
		AutoGoback:   s.settings.AutoGoback,
		ChaseMode:    s.settings.ChaseMode,
		ControlMode:  mode,
		Pins:         wirePins,
	}
}

func (c *Coordinator) GetControlMode(accountID int) string {
	s := c.getOrCreate(accountID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.goback.Manual.Mode == "" {
		return model.ControlAutoActive
	}
	return s.goback.Manual.Mode
}

func (s *accountSession) clearYieldHostTrackingLocked() {
	s.hasManualYieldHostEnd = false
	s.manualYieldHostEndMs = 0
	s.pendingYieldHostAnchor = false
}

func combatDecisionToAction(d CombatDecision) (model.ActionItem, bool) {
	switch d.Kind {
	case CombatSetFlag:
		a := model.NewAction("set_flag")
		a.Flag = d.Flag
		return a, true
	case CombatGotoPlayer:
		a := model.NewAction("goto_player")
		a.TargetCharID = d.TargetCharID
		return a, true
	case CombatMoveTo:
		a := model.NewAction("move_to")
		a.TargetCharID = d.TargetCharID
		a.X = d.X
		a.Y = d.Y
		return a, true
	case CombatCastCC:
		a := model.NewAction("cast_cc")
		a.TargetCharID = d.TargetCharID
		a.SkillIndex = d.SkillIndex
		a.SkillType = d.SkillType
		return a, true
	case CombatCastDPS:
		a := model.NewAction("cast_dps")
		a.TargetCharID = d.TargetCharID
		a.SkillIndex = d.SkillIndex
		a.SkillType = d.SkillType
		return a, true
	default:
		_ = math.MaxInt64
		return model.ActionItem{}, false
	}
}
