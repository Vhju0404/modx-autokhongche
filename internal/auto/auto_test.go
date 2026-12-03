package auto

import (
	"testing"

	"auto-khong-che/internal/model"
)

func TestCombatAutoBlackFlagAndCcPriorityAndDpsFallback(t *testing.T) {
	now := int64(100000)
	rt := &CombatRuntimeState{}
	settings := model.DefaultAccountAutoSettings()
	settings.PinnedTargets = []model.TargetPin{
		{CharID: 555, CharName: "TargetA", ClanID: -1, Enabled: true, Priority: 0},
	}

	target := model.ScannedCharDTO{
		CharID: 555, Name: "TargetA", ClanID: 10, X: 220, Y: 200,
		HP: 500000, MaxHP: 500000, CFlag: 1,
	}
	skills := []model.SkillDTO{
		{Index: 0, TemplateType: 0, SkillKind: 1, Dx: 150, CoolDown: 500, MpCost: 10},
		{Index: 1, TemplateType: 20, SkillKind: 1, Dx: 200, CoolDown: 15000, MpCost: 50},
		{Index: 2, TemplateType: 22, SkillKind: 1, Dx: 200, CoolDown: 20000, MpCost: 50},
		{Index: 3, TemplateType: 6, SkillKind: 1, Dx: 200, CoolDown: 25000, MpCost: 50},
	}

	// 1. Chưa bật cờ -> tự bật cờ đen (8)
	d1 := EvaluateCombat(CombatTickInput{
		NowMs: now, Connected: true, ControlMode: model.ControlAutoActive,
		Me:          model.SelfCharDTO{Planet: 0, MapID: 5, X: 200, Y: 200, HP: 100000, MP: 10000, CFlag: 0},
		Skills:      skills,
		NearbyChars: []model.ScannedCharDTO{target},
		Settings:    settings,
		Runtime:     rt,
	})
	if d1.Kind != CombatSetFlag || d1.Flag != BlackFlag {
		t.Fatalf("kỳ vọng bật cờ đen 8, nhận %+v", d1)
	}

	// 2. Đã bật cờ đen -> ưu tiên DCTT (20)
	me := model.SelfCharDTO{Planet: 0, MapID: 5, X: 200, Y: 200, HP: 100000, MP: 10000, CFlag: 8}
	d2 := EvaluateCombat(CombatTickInput{
		NowMs: now, Connected: true, ControlMode: model.ControlAutoActive,
		Me: me, Skills: skills, NearbyChars: []model.ScannedCharDTO{target}, Settings: settings, Runtime: rt,
	})
	if d2.Kind != CombatCastCC || d2.SkillType != 20 || d2.TargetCharID != 555 {
		t.Fatalf("kỳ vọng CastCC skill 20, nhận %+v", d2)
	}

	// 3. Mục tiêu đang bị Thôi miên còn 3s -> CanRide() = true -> không chồng CC, chuyển sang đánh thường!
	targetCC := target
	targetCC.HasStatusEff2 = true
	targetCC.StatusEffectEnd2Ms = now + 5000
	rt.LastSkillSendMs = 0
	d3 := EvaluateCombat(CombatTickInput{
		NowMs: now + 2000, Connected: true, ControlMode: model.ControlAutoActive,
		Me: me, Skills: skills, NearbyChars: []model.ScannedCharDTO{targetCC}, Settings: settings, Runtime: rt,
	})
	if d3.Kind != CombatCastDPS || d3.SkillType != 0 {
		t.Fatalf("kỳ vọng fallback đánh thường khi mục tiêu đang dính CC, nhận %+v", d3)
	}

	// 4. Trước khi hết Thôi miên 0.8s (< 1s gối đầu) -> CanRide() = false -> bồi CC gối đầu ngay!
	rt.LastSkillSendMs = 0
	d4 := EvaluateCombat(CombatTickInput{
		NowMs: now + 4200, Connected: true, ControlMode: model.ControlAutoActive,
		Me: me, Skills: skills, NearbyChars: []model.ScannedCharDTO{targetCC}, Settings: settings, Runtime: rt,
	})
	if d4.Kind != CombatCastCC || d4.SkillType != 20 {
		t.Fatalf("kỳ vọng gối đầu CC trước khi hết 1s, nhận %+v", d4)
	}

	// 5. Né bất tử hồi sinh (monkeyEndTimeMs)
	targetInvul := target
	targetInvul.MonkeyEndTimeMs = now + 8000
	d5 := EvaluateCombat(CombatTickInput{
		NowMs: now + 5000, Connected: true, ControlMode: model.ControlAutoActive,
		Me: me, Skills: skills, NearbyChars: []model.ScannedCharDTO{targetInvul}, Settings: settings, Runtime: rt,
	})
	if d5.Kind != CombatIdle {
		t.Fatalf("kỳ vọng bỏ qua mục tiêu đang bất tử hồi sinh, nhận %+v", d5)
	}
}

func TestGobackAndManualOverride(t *testing.T) {
	hostNow := int64(1_700_000_000_000)
	coord := NewCoordinatorWithClock(func() int64 { return hostNow })

	settings := model.DefaultAccountAutoSettings()
	settings.TargetMapID = 85
	settings.TargetZoneID = 5
	settings.AutoGoback = true
	coord.UpdateConfig(1, settings, nil, true)

	// 1. Đang ở làng (map 0) -> Goback goto_map 85
	out1 := coord.OnTickState(model.StateMsg{
		AccountID: 1, NowMs: 5000, Connected: true,
		Me: model.SelfCharDTO{Planet: 0, MapID: 0, ZoneID: 0, HP: 1000},
	})
	if out1.GobackDecision.Kind != GobackGotoMap || out1.GobackDecision.MapID != 85 {
		t.Fatalf("kỳ vọng goto_map 85, nhận %+v", out1.GobackDecision)
	}

	// 2. Người dùng bấm phím tắt trong tab game (đồng hồ client nhỏ 5000 vs host Unix epoch) -> nhường quyền 3s
	coord.OnManualEvent(model.ManualEventMsg{AccountID: 1, Kind: model.ManualEventHotkey, Detail: "KeyA"}, 3000)
	hostNow += 1000
	out2 := coord.OnTickState(model.StateMsg{
		AccountID: 1, NowMs: 6000, Connected: true,
		Me: model.SelfCharDTO{Planet: 0, MapID: 0, ZoneID: 0, HP: 1000},
	})
	if out2.ControlMode != model.ControlManualYield || len(out2.Actions) != 0 {
		t.Fatalf("kỳ vọng nhường thao tác tay và không gửi lệnh, nhận %+v", out2)
	}

	// 3. Sau 3.5s -> tự khôi phục AutoActive
	hostNow += 3000
	out3 := coord.OnTickState(model.StateMsg{
		AccountID: 1, NowMs: 9000, Connected: true,
		Me: model.SelfCharDTO{Planet: 0, MapID: 0, ZoneID: 0, HP: 1000},
	})
	if out3.ControlMode != model.ControlAutoActive || out3.GobackDecision.Kind != GobackGotoMap {
		t.Fatalf("kỳ vọng hết yield tự quay lại AutoActive + goto_map, nhận %+v", out3)
	}

	// 4. Người dùng chủ động chuyển sang map 5 -> ManualMapOverride, KHÔNG BAO GIỜ kéo ngược về map 85!
	coord.OnManualEvent(model.ManualEventMsg{AccountID: 1, Kind: model.ManualEventMapChange, NewMapID: 5}, 3000)
	hostNow += 60000
	out4 := coord.OnTickState(model.StateMsg{
		AccountID: 1, NowMs: 69000, Connected: true,
		Me: model.SelfCharDTO{Planet: 0, MapID: 5, ZoneID: 1, HP: 1000},
	})
	if out4.ControlMode != model.ControlManualMapOverride || len(out4.Actions) != 0 {
		t.Fatalf("người dùng tự chuyển map nhưng auto vẫn kéo ngược: %+v", out4)
	}

	// 5. Người dùng bấm "Tiếp tục" -> hủy nhường tay, đi lại map 85
	coord.ResumeAuto(1)
	out5 := coord.OnTickState(model.StateMsg{
		AccountID: 1, NowMs: 72000, Connected: true,
		Me: model.SelfCharDTO{Planet: 0, MapID: 5, ZoneID: 1, HP: 1000},
	})
	if out5.ControlMode != model.ControlAutoActive || out5.GobackDecision.Kind != GobackGotoMap {
		t.Fatalf("sau ResumeAuto phải về lại map 85, nhận %+v", out5)
	}
}
