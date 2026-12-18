package chart

import "sort"

// SoundKind 是打击音事件类型。
type SoundKind string

const (
	SoundOwn        SoundKind = "own"
	SoundSupplement SoundKind = "supplement"
)

// SoundEvent 是判定线打击音事件（已按时间合并）。
type SoundEvent struct {
	Time float64   `json:"time"`
	Kind SoundKind `json:"kind"`
	Side Side      `json:"side"`
}

// SideSound 是 1P / 2P 打击音开关：最多只有一侧开启。
type SideSound struct {
	Red  bool `json:"red"`
	Blue bool `json:"blue"`
}

// ToggleSideSound 点一侧的静音按钮：开启另一侧时自动关掉原来那侧，再点一次是全部关闭。
func ToggleSideSound(state SideSound, side Side) SideSound {
	if (side == SideRed && state.Red) || (side == SideBlue && state.Blue) {
		return SideSound{}
	}
	return SideSound{Red: side == SideRed, Blue: side == SideBlue}
}

// HitSoundEvents 判定线打击音事件（按时间合并，同时间只产生一个事件）。
func HitSoundEvents(notes []MNote, enabled Side) []SoundEvent {
	if enabled != SideRed && enabled != SideBlue {
		return []SoundEvent{}
	}
	type sides struct{ red, blue bool }
	byTime := map[float64]*sides{}
	var order []float64
	for _, ev := range HitEvents(notes) {
		t := jsRound(ev.Time)
		s, ok := byTime[t]
		if !ok {
			s = &sides{}
			byTime[t] = s
			order = append(order, t)
		}
		if ev.Side == SideRed {
			s.red = true
		} else {
			s.blue = true
		}
	}
	out := make([]SoundEvent, 0, len(order))
	for _, t := range order {
		s := byTime[t]
		if (enabled == SideRed && s.red) || (enabled == SideBlue && s.blue) {
			out = append(out, SoundEvent{Time: t, Kind: SoundOwn, Side: enabled})
		} else {
			other := SideBlue
			if enabled == SideBlue {
				other = SideRed
			}
			out = append(out, SoundEvent{Time: t, Kind: SoundSupplement, Side: other})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Time < out[b].Time })
	return out
}