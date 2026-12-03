package auto

import (
	"sort"

	"auto-khong-che/internal/model"
)

const (
	BlackFlag                = 8
	DeadStatusA              = 5
	DeadStatusB              = 14
	TournamentMapID          = 113
	CanRideOverlapWindowMs   = int64(1000)
	CanRideMinRideBlocks     = 2
	GotoCooldownMs           = int64(2001)
	SkillSendThrottleMs      = int64(151)
	SkillDirectSendLockoutMs = int64(1350)
	MoveThrottleMs           = int64(300)
	FlagSendThrottleMs       = int64(1000)
	NormalSkillMinCooldownMs = int64(415)
)

// CombatKind loại quyết định chiến đấu cho 1 tick.
type CombatKind string

const (
	CombatNone       CombatKind = "none"
	CombatIdle       CombatKind = "idle"
	CombatYielded    CombatKind = "yielded"
	CombatSetFlag    CombatKind = "set_flag"
	CombatGotoPlayer CombatKind = "goto_player"
	CombatMoveTo     CombatKind = "move_to"
	CombatCastCC     CombatKind = "cast_cc"
	CombatCastDPS    CombatKind = "cast_dps"
)

// CombatDecision đầu ra từ CombatDecisionEngine.
type CombatDecision struct {
	Kind         CombatKind
	TargetCharID int
	SkillIndex   int
	SkillType    int
	X            int
	Y            int
	Flag         int
	Reason       string
}

// CombatRuntimeState bộ đếm chống spam riêng cho từng phiên acc.
type CombatRuntimeState struct {
	LastFlagSentMs   int64
	LastGotoPlayerMs int64
	LastSkillSendMs  int64
	LastMoveMs       int64
}

func (r *CombatRuntimeState) Reset() {
	r.LastFlagSentMs = 0
	r.LastGotoPlayerMs = 0
	r.LastSkillSendMs = 0
	r.LastMoveMs = 0
}

// CombatTickInput đầu vào sạch (thuần dữ liệu) cho 1 nhịp đánh giá chiến đấu.
type CombatTickInput struct {
	NowMs        int64
	Connected    bool
	IsMapLoading bool
	ControlMode  string
	Me           model.SelfCharDTO
	Skills       []model.SkillDTO
	NearbyChars  []model.ScannedCharDTO
	Settings     model.AccountAutoSettings
	SharedPins   []model.TargetPin
	Runtime      *CombatRuntimeState
}

// EvaluateCombat chạy toàn bộ logic Auto Khống Chế + đánh skill sát thương thường.
func EvaluateCombat(in CombatTickInput) CombatDecision {
	rt := in.Runtime
	if rt == nil {
		rt = &CombatRuntimeState{}
	}
	if !in.Connected || isSelfDead(in.Me) {
		return CombatDecision{Kind: CombatNone, Reason: "caster_dead_or_disconnected"}
	}
	if in.ControlMode != model.ControlAutoActive {
		return CombatDecision{Kind: CombatYielded, Reason: "control_mode_" + in.ControlMode}
	}
	if in.IsMapLoading {
		return CombatDecision{Kind: CombatIdle, Reason: "map_loading"}
	}

	mergedPins := MergePins(in.Settings, in.SharedPins)
	if len(mergedPins) == 0 {
		return CombatDecision{Kind: CombatIdle, Reason: "no_enabled_pins"}
	}

	if in.Me.CFlag == 0 && (rt.LastFlagSentMs <= 0 || in.NowMs-rt.LastFlagSentMs >= FlagSendThrottleMs) {
		rt.LastFlagSentMs = in.NowMs
		return CombatDecision{Kind: CombatSetFlag, Flag: BlackFlag, Reason: "auto_black_flag"}
	}

	target, failure := selectCombatTarget(in, rt, mergedPins)
	if failure != nil {
		return *failure
	}
	if target == nil {
		return CombatDecision{Kind: CombatIdle, Reason: "no_valid_attackable_target"}
	}
	if isTargetInvul(*target, in.NowMs) {
		return CombatDecision{Kind: CombatIdle, Reason: "target_monkey_invul"}
	}
	if in.Me.MobHold {
		return CombatDecision{Kind: CombatIdle, Reason: "caster_mob_hold"}
	}

	canRide := IsTargetProtectedByCanRide(*target, in.NowMs)
	if !canRide {
		if cc := selectReadyCcSkill(in.Me, in.Skills, in.NowMs); cc != nil {
			if isInRange(in.Me, *target, cc.Dx) {
				if rt.LastSkillSendMs > 0 && in.NowMs < rt.LastSkillSendMs+SkillSendThrottleMs {
					return CombatDecision{Kind: CombatIdle, Reason: "cc_send_throttle"}
				}
				if cc.TemplateType != 6 {
					rt.LastSkillSendMs = in.NowMs + SkillDirectSendLockoutMs
				} else {
					rt.LastSkillSendMs = in.NowMs
				}
				return CombatDecision{
					Kind:         CombatCastCC,
					TargetCharID: target.CharID,
					SkillIndex:   cc.Index,
					SkillType:    cc.TemplateType,
					Reason:       "cast_cc",
				}
			}
			return tryApproach(in.NowMs, in.Me, rt, *target, "approach_for_cc", "approach_cc_throttled_or_locked")
		}
	}

	if !in.Settings.NormalDpsEnabled {
		if canRide {
			return CombatDecision{Kind: CombatIdle, Reason: "target_already_cc_normal_dps_off"}
		}
		return CombatDecision{Kind: CombatIdle, Reason: "cc_on_cooldown_normal_dps_off"}
	}
	return evaluateNormalDps(in.NowMs, in.Me, in.Skills, rt, *target, canRide)
}

// IsTargetProtectedByCanRide phản chiếu 1-1 Char.CanRide() (gối đầu TDHS <2s, Thôi miên/Choáng <1s, Trói).
func IsTargetProtectedByCanRide(t model.ScannedCharDTO, nowMs int64) bool {
	if (!t.IsVisible || t.RideBlockCount < CanRideMinRideBlocks) &&
		(!t.HasStatusEff2 || t.StatusEffectEnd2Ms-CanRideOverlapWindowMs < nowMs) &&
		(!t.HasStatusEff1 || t.StatusEffectEnd1Ms-CanRideOverlapWindowMs < nowMs) {
		return t.HoldEffID != 0
	}
	return true
}

// IsAttackable kiểm tra luật cờ / PK chuẩn NRO (AutoCombatModule.IsStunTarget).
func IsAttackable(me model.SelfCharDTO, t model.ScannedCharDTO, mapID int) bool {
	if isCharDead(t) {
		return false
	}
	if mapID == TournamentMapID {
		return t.CTypePk == 3 || t.CTypePk == 5
	}
	return (me.CFlag == BlackFlag && t.CFlag != 0) ||
		(me.CFlag != 0 && t.CFlag == BlackFlag) ||
		(me.CFlag != t.CFlag && me.CFlag != 0 && t.CFlag != 0) ||
		(t.CTypePk == 3 && me.CTypePk == 3) ||
		(me.CTypePk == 5 || t.CTypePk == 5) ||
		(me.CTypePk == 1 && t.CTypePk == 1) ||
		(me.CTypePk == 4 && t.CTypePk == 4)
}

// EffectiveDpsCooldownMs tính thời gian hồi chiêu thực tế của skill đánh thường.
func EffectiveDpsCooldownMs(sk model.SkillDTO) int64 {
	if sk.TemplateType == 7 || sk.TemplateType == 18 {
		return int64(sk.CoolDown) + 500
	}
	scaled := int64(sk.CoolDown) * 6
	if scaled > 2074 {
		return scaled / 5
	}
	return NormalSkillMinCooldownMs
}

func selectCombatTarget(
	in CombatTickInput,
	rt *CombatRuntimeState,
	mergedPins []model.TargetPin,
) (*model.ScannedCharDTO, *CombatDecision) {
	if in.Settings.ChaseMode {
		if chaseID, ok := GetPrimaryChaseCharID(mergedPins); ok {
			for i := range in.NearbyChars {
				if in.NearbyChars[i].CharID == chaseID {
					cand := in.NearbyChars[i]
					if isCharDead(cand) || isTargetInvul(cand, in.NowMs) || !IsAttackable(in.Me, cand, in.Me.MapID) {
						d := CombatDecision{Kind: CombatIdle, Reason: "chase_target_dead_invul_or_unattackable"}
						return nil, &d
					}
					return &cand, nil
				}
			}
			if fb := findFirstValidLocal(in); fb != nil {
				return fb, nil
			}
			if in.IsMapLoading {
				d := CombatDecision{Kind: CombatIdle, Reason: "chase_map_loading"}
				return nil, &d
			}
			if rt.LastGotoPlayerMs > 0 && in.NowMs-rt.LastGotoPlayerMs < GotoCooldownMs {
				d := CombatDecision{Kind: CombatIdle, Reason: "chase_goto_cooldown"}
				return nil, &d
			}
			rt.LastGotoPlayerMs = in.NowMs
			d := CombatDecision{Kind: CombatGotoPlayer, TargetCharID: chaseID, Reason: "chase_goto_player"}
			return nil, &d
		}
	}
	if local := findFirstValidLocal(in); local != nil {
		return local, nil
	}
	d := CombatDecision{Kind: CombatIdle, Reason: "no_valid_attackable_target"}
	return nil, &d
}

func findFirstValidLocal(in CombatTickInput) *model.ScannedCharDTO {
	matches := SelectTargets(in.Settings, in.SharedPins, in.NearbyChars)
	for _, m := range matches {
		c := m.Target
		if !isCharDead(c) && !isTargetInvul(c, in.NowMs) && IsAttackable(in.Me, c, in.Me.MapID) {
			cp := c
			return &cp
		}
	}
	return nil
}

func selectReadyCcSkill(me model.SelfCharDTO, skills []model.SkillDTO, nowMs int64) *model.SkillDTO {
	var prio []int
	if me.Planet == 2 {
		prio = []int{23}
	} else {
		prio = []int{20, 22, 6}
	}
	for _, ttype := range prio {
		for i := range skills {
			sk := skills[i]
			if sk.TemplateType == ttype &&
				!sk.CanNotUse &&
				me.MP >= sk.MpCost &&
				(sk.LastUseMs <= 0 || sk.LastUseMs+int64(sk.CoolDown) <= nowMs) {
				cp := sk
				return &cp
			}
		}
	}
	return nil
}

func evaluateNormalDps(
	nowMs int64,
	me model.SelfCharDTO,
	skills []model.SkillDTO,
	rt *CombatRuntimeState,
	target model.ScannedCharDTO,
	canRide bool,
) CombatDecision {
	ready := make([]model.SkillDTO, 0, len(skills))
	for _, sk := range skills {
		if isNormalDpsReady(sk, me.MP, nowMs) {
			ready = append(ready, sk)
		}
	}
	if len(ready) == 0 {
		return CombatDecision{Kind: CombatIdle, Reason: "all_skills_on_cooldown_or_no_mp"}
	}
	sort.Slice(ready, func(i, j int) bool {
		if ready[i].CoolDown != ready[j].CoolDown {
			return ready[i].CoolDown > ready[j].CoolDown
		}
		return ready[i].Index < ready[j].Index
	})
	for _, sk := range ready {
		if isInRange(me, target, sk.Dx) {
			if rt.LastSkillSendMs > 0 && nowMs < rt.LastSkillSendMs+SkillSendThrottleMs {
				return CombatDecision{Kind: CombatIdle, Reason: "dps_send_throttle"}
			}
			rt.LastSkillSendMs = nowMs
			reason := "cast_dps_cc_unavailable"
			if canRide {
				reason = "cast_dps_during_cc"
			}
			return CombatDecision{
				Kind:         CombatCastDPS,
				TargetCharID: target.CharID,
				SkillIndex:   sk.Index,
				SkillType:    sk.TemplateType,
				Reason:       reason,
			}
		}
	}
	return tryApproach(nowMs, me, rt, target, "approach_for_dps", "approach_dps_throttled_or_locked")
}

func tryApproach(
	nowMs int64,
	me model.SelfCharDTO,
	rt *CombatRuntimeState,
	target model.ScannedCharDTO,
	moveReason, throttledReason string,
) CombatDecision {
	if !me.IsLockKey && (rt.LastMoveMs <= 0 || nowMs-rt.LastMoveMs > MoveThrottleMs) {
		rt.LastMoveMs = nowMs
		return CombatDecision{
			Kind:         CombatMoveTo,
			TargetCharID: target.CharID,
			X:            target.X,
			Y:            target.Y,
			Reason:       moveReason,
		}
	}
	return CombatDecision{Kind: CombatIdle, Reason: throttledReason}
}

func isNormalDpsReady(sk model.SkillDTO, mp int64, nowMs int64) bool {
	if sk.SkillKind == 2 || sk.SkillKind == 3 {
		return false
	}
	switch sk.TemplateType {
	case 6, 7, 10, 11, 12, 13, 14, 19, 20, 21, 22, 23:
		return false
	}
	if sk.CanNotUse || mp < sk.MpCost {
		return false
	}
	eff := EffectiveDpsCooldownMs(sk)
	return sk.LastUseMs <= 0 || nowMs-sk.LastUseMs > eff
}

func isInRange(me model.SelfCharDTO, t model.ScannedCharDTO, skillDx int) bool {
	if skillDx <= 0 {
		return false
	}
	maxRange := int64(skillDx) * 5 / 3
	dx := int64(me.X) - int64(t.X)
	if dx < 0 {
		dx = -dx
	}
	dy := int64(me.Y) - int64(t.Y)
	if dy < 0 {
		dy = -dy
	}
	return dx < maxRange && dy < maxRange
}

func isSelfDead(me model.SelfCharDTO) bool {
	return me.MeDead || me.HP <= 0 || me.Status == DeadStatusA || me.Status == DeadStatusB
}

func isCharDead(t model.ScannedCharDTO) bool {
	return t.HP <= 0 || t.Status == DeadStatusA || t.Status == DeadStatusB
}

func isTargetInvul(t model.ScannedCharDTO, nowMs int64) bool {
	return t.MonkeyEndTimeMs > 0 && nowMs <= t.MonkeyEndTimeMs
}
