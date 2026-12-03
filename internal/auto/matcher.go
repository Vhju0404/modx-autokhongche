package auto

import (
	"sort"
	"strings"

	"auto-khong-che/internal/model"
)

// MatchedTarget kết quả khớp 1 người chơi trong khu với pin mục tiêu.
type MatchedTarget struct {
	Target       model.ScannedCharDTO
	MatchedPin   model.TargetPin
	IsAccountPin bool
}

type mergedPinEntry struct {
	pin            model.TargetPin
	isAccountScope bool
	order          int
}

// MergePins gộp danh sách mục tiêu riêng của acc và danh sách dùng chung (đã lọc enabled & dedup).
func MergePins(settings model.AccountAutoSettings, sharedPins []model.TargetPin) []model.TargetPin {
	entries := mergePinsInternal(settings, sharedPins)
	out := make([]model.TargetPin, len(entries))
	for i, e := range entries {
		out[i] = e.pin
	}
	return out
}

// SelectTargets lọc các nhân vật trong khu khớp danh sách ghim, sắp theo ưu tiên.
func SelectTargets(
	settings model.AccountAutoSettings,
	sharedPins []model.TargetPin,
	nearby []model.ScannedCharDTO,
) []MatchedTarget {
	if len(nearby) == 0 {
		return nil
	}
	merged := mergePinsInternal(settings, sharedPins)
	if len(merged) == 0 {
		return nil
	}
	matched := make([]MatchedTarget, 0, len(nearby))
	for _, cand := range nearby {
		if cand.CharID <= 0 {
			continue
		}
		for _, entry := range merged {
			if isPinMatch(entry.pin, cand) {
				matched = append(matched, MatchedTarget{
					Target:       cand,
					MatchedPin:   entry.pin,
					IsAccountPin: entry.isAccountScope,
				})
				break
			}
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].MatchedPin.Priority != matched[j].MatchedPin.Priority {
			return matched[i].MatchedPin.Priority < matched[j].MatchedPin.Priority
		}
		if matched[i].IsAccountPin != matched[j].IsAccountPin {
			return matched[i].IsAccountPin
		}
		return matched[i].Target.CharID < matched[j].Target.CharID
	})
	return matched
}

// GetPrimaryChaseCharID trả về CharID đầu tiên để bám đuổi (nếu có).
func GetPrimaryChaseCharID(mergedPins []model.TargetPin) (int, bool) {
	for _, p := range mergedPins {
		if p.Enabled && p.CharID > 0 {
			return p.CharID, true
		}
	}
	return 0, false
}

func isPinMatch(pin model.TargetPin, cand model.ScannedCharDTO) bool {
	if pin.CharID > 0 && cand.CharID == pin.CharID {
		return true
	}
	if pin.ClanID >= 0 && cand.ClanID != -1 && cand.ClanID == pin.ClanID {
		return true
	}
	if pin.CharName != "" && strings.EqualFold(strings.TrimSpace(cand.Name), pin.CharName) {
		return true
	}
	return false
}

func mergePinsInternal(settings model.AccountAutoSettings, sharedPins []model.TargetPin) []mergedPinEntry {
	deduped := make(map[string]mergedPinEntry)
	order := 0

	addPin := func(raw model.TargetPin, isAcc bool) {
		if !raw.Enabled {
			return
		}
		raw.Normalize()
		if !raw.HasAnyMatcher() {
			return
		}
		key := raw.DedupKey()
		curOrder := order
		order++
		existing, ok := deduped[key]
		if !ok {
			deduped[key] = mergedPinEntry{pin: raw, isAccountScope: isAcc, order: curOrder}
			return
		}
		replace := raw.Priority < existing.pin.Priority ||
			(raw.Priority == existing.pin.Priority && isAcc && !existing.isAccountScope)
		if replace {
			deduped[key] = mergedPinEntry{
				pin:            raw,
				isAccountScope: existing.isAccountScope || isAcc,
				order:          existing.order,
			}
		}
	}

	for _, raw := range settings.PinnedTargets {
		addPin(raw, true)
	}
	if settings.UseSharedPins {
		for _, raw := range sharedPins {
			addPin(raw, false)
		}
	}

	out := make([]mergedPinEntry, 0, len(deduped))
	for _, v := range deduped {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].pin.Priority != out[j].pin.Priority {
			return out[i].pin.Priority < out[j].pin.Priority
		}
		if out[i].isAccountScope != out[j].isAccountScope {
			return out[i].isAccountScope
		}
		return out[i].order < out[j].order
	})
	return out
}
