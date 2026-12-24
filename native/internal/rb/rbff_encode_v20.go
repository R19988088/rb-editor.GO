package rb

import (
	"fmt"
	"math"
	"sort"

	"rbeditor/internal/chart"
)

// encodeRbffV20 写出 RBFF v20（ReflecBeat 2.1 / iOS libvalanga _vlg_rf_parse 布局）。
// 触发条件：谱面含 BigBang / Switch（KindBigBang / KindSwitch）或 c.Version >= 20。
// 与 parseRbffV20 的字段/校验一一对应；v20 没有旧版 slide 表，因此混入 KindSlide 时直接报错。
func encodeRbffV20(c *chart.ChartData, endTime float64) ([]byte, error) {
	notes := make([]chart.MNote, len(c.Notes))
	copy(notes, c.Notes)
	sort.SliceStable(notes, func(a, b int) bool { return notes[a].Time < notes[b].Time })
	if len(notes) >= 0x8000 {
		return nil, fmt.Errorf("RBFF v20 音符数量超过 %d（当前 %d）", 0x7fff, len(notes))
	}
	indexOf := make(map[string]int, len(notes))
	for i := range notes {
		indexOf[notes[i].ID] = i
	}
	flyOf := func(n *chart.MNote) int {
		fly := c.FlyTime
		if n.Fly != nil {
			fly = *n.Fly
		}
		return int(math.Max(1, jsRound(fly)))
	}

	chainLast := map[int]int{}
	chainNext := map[int]int{}
	chainSeg := map[int]int{}
	for _, group := range c.Chains {
		nums := make([]int, 0, len(group))
		for _, id := range group {
			if idx, ok := indexOf[id]; ok {
				nums = append(nums, idx)
			}
		}
		sort.SliceStable(nums, func(a, b int) bool { return notes[nums[a]].Time < notes[nums[b]].Time })
		for i, num := range nums {
			last := 0xffff
			if i > 0 {
				last = nums[i-1]
			}
			next := 0xffff
			if i+1 < len(nums) {
				next = nums[i+1]
			}
			chainLast[num] = last
			chainNext[num] = next
			chainSeg[num] = i
		}
	}

	reflectOf := map[int][]int{}
	fromOf := map[int]int{}
	for _, l := range c.Links {
		from, okFrom := indexOf[l.From]
		to, okTo := indexOf[l.To]
		if !okFrom || !okTo {
			continue
		}
		// v20 BigBang / Switch 要求 reflectCount=0 且 fromNote=-1，不写反射链。
		if isV20Special(notes[from].Kind) || isV20Special(notes[to].Kind) {
			continue
		}
		reflectOf[from] = append(reflectOf[from], to)
		if _, has := fromOf[to]; !has {
			fromOf[to] = from
		}
	}

	bpm0 := 150.0
	if len(c.BpmEvents) > 0 && c.BpmEvents[0].Bpm != 0 {
		bpm0 = c.BpmEvents[0].Bpm
	}
	events := make([]chart.BpmEvent, 0, len(c.BpmEvents))
	for _, ev := range c.BpmEvents {
		if ev.Time > 0 && ev.Bpm > 0 {
			events = append(events, ev)
		}
	}
	if len(events) >= 0x8000 {
		return nil, fmt.Errorf("RBFF v20 BPM 事件过多（%d）", len(events))
	}
	cpTotal := 0
	for i := range notes {
		n := &notes[i]
		switch n.Kind {
		case chart.KindSlide:
			return nil, fmt.Errorf("RBFF v20 不支持旧版 Slide 音符（音符 %s）；请升级该音符为 Switch 或移除", n.ID)
		case chart.KindSwitch:
			if len(n.SwitchPath) == 0 {
				return nil, fmt.Errorf("Switch 音符 %s 缺少检查点（至少 1 个）", n.ID)
			}
			cpTotal += len(n.SwitchPath)
		case chart.KindBigBang:
			pos := int(math.Round(n.Lane))
			switch pos {
			case 0, 1, 3, 5, 6:
			default:
				return nil, fmt.Errorf("BigBang 音符 %s 的 position=%d 非法（只允许 0/1/3/5/6）", n.ID, pos)
			}
		}
	}
	if cpTotal >= 0x8000 {
		return nil, fmt.Errorf("RBFF v20 Switch 检查点过多（%d）", cpTotal)
	}

	w := &rbWriter{buf: make([]byte, 0, 1024)}
	w.bytes(rbffMagic)
	w.u32(20)
	w.zeros(8)
	w.f32(bpm0)
	w.i32(jsRound(endTime))
	w.i32(0)
	w.u16(float64(len(notes)))
	w.u16(float64(len(events)))
	w.u16(0) // +0x20 兼容上限（<= noteCount）
	w.zeros(2)
	w.u16(float64(cpTotal)) // +0x24 Switch SOP 条数
	w.zeros(6)

	for i := range notes {
		n := &notes[i]
		fly := flyOf(n)
		hit := jsRound(n.Time)
		spawn := hit - float64(fly)
		special := isV20Special(n.Kind)
		reflect := reflectOf[i]
		fromNote := 0xffff
		if f, ok := fromOf[i]; ok {
			fromNote = f
		}
		if special {
			reflect = nil
			fromNote = 0xffff
		}
		w.i32(spawn)
		w.u32(uint32(fly))
		w.u16(float64(i))
		w.u16(float64(fromNote))
		w.u16(float64(len(reflect)))
		for _, r := range reflect {
			w.u16(float64(r))
		}

		same := 0
		if n.Raw != nil {
			same = n.Raw.SameTimeReflects
		}
		typ := 0
		pos := n.Lane
		top := 0
		if n.IsTop() {
			top = 1
		}
		long := 0.0
		switch n.Kind {
		case chart.KindBigBang:
			typ = 3
			long = 0
			pos = float64(int(math.Round(n.Lane)))
		case chart.KindSwitch:
			typ = 4
			long = 0
			pos = float64(clampV20Int(int(math.Round(n.Lane)), 0, 6))
		case chart.KindLong:
			typ = 1
			long = clampF(jsRound(n.GetLongTime()), 0, 32767)
			if n.IsRandom() {
				pos = -1 // 语料里 Type=1 长按也可为随机轨 position=-1（如 3 A.M. / 50th Memorial Songs）
			}
		default:
			typ = 0
			if n.IsRandom() {
				pos = -1 // v20 普通音符负位置：解析回退到随机轨
			}
		}
		if special {
			top = 0
		}
		w.u8(float64(same))
		if n.Side == chart.SideRed {
			w.u8(0)
		} else {
			w.u8(1)
		}
		w.u8(float64(top))
		w.u8(float64(typ))
		w.u16(long)
		w.i16(clampV20Int(int(jsRound(pos)), -4, 6))

		// body +8..+9：VoFlag（VO 音符 = 2；语料 5743 普通 + 3510 长按 + 36 BigBang 带 2）；+10..+11 恒 0。
		if n.IsVo() {
			w.u16(2)
		} else if n.Raw != nil && n.Raw.VoRaw != 0 {
			w.u16(float64(n.Raw.VoRaw & 0xffff))
		} else {
			w.u16(0)
		}
		w.u16(0)
		last, hasLast := chainLast[i]
		next, hasNext := chainNext[i]
		inChain := (hasLast || hasNext) && !special
		flag := 0
		if n.Raw != nil {
			// 保留 0x02 / 0x04 / 0x10（非 BigBang 也可能带）/ 0x20 原值。
			flag |= n.Raw.ExtraFlags & 0x36
		}
		if n.IsPlain() {
			flag |= 0x01
		}
		if inChain {
			flag |= 0x08
		}
		if n.Kind == chart.KindBigBang {
			flag |= 0x10
		}
		w.u8(float64(flag))
		// body +13..+15 恒 0，+16 拍内相位字节（1/48 拍，0..47；无 Raw 的新建音符写 0），+17..+23 恒 0。
		phase := 0
		if n.Raw != nil {
			phase = n.Raw.BeatPhase & 0xff
		}
		w.zeros(3)
		w.u8(float64(phase))
		w.zeros(7)

		if inChain {
			nextVal := 0xffff
			if hasNext {
				nextVal = next
			}
			lastVal := 0xffff
			if hasLast {
				lastVal = last
			}
			nextTime := 0.0
			if hasNext && next != 0xffff {
				nextTime = jsRound(notes[next].Time - hit)
			}
			seg := 0
			if s, ok := chainSeg[i]; ok {
				seg = s
			}
			w.u16(float64(lastVal))
			w.u16(float64(nextVal))
			w.u8(float64(seg))
			w.u8(0)
			w.u16(clampF(nextTime, 0, maxU16))
			w.zeros(4)
		}
	}

	// 中段事件：u16 type=3、+4 i32 time、+0x10 f32 bpm，共 36 字节
	for _, ev := range events {
		w.u16(3)
		w.u16(0)
		w.i32(jsRound(ev.Time))
		w.zeros(8)
		w.f32(ev.Bpm)
		w.zeros(16)
	}

	// Switch SOP 检查点表：按 Switch 音符索引顺序成块写出（保证同一 parent 连续、seq 从 0 递增）。
	for i := range notes {
		n := &notes[i]
		if n.Kind != chart.KindSwitch {
			continue
		}
		hit := int(jsRound(n.Time))
		for seq, cp := range n.SwitchPath {
			ct := int(jsRound(cp.Time))
			delta := ct - hit
			if delta <= 0 {
				return nil, fmt.Errorf("Switch 音符 %s 检查点 #%d 时间 %.0f 必须晚于命中时间 %.0f", n.ID, seq, cp.Time, n.Time)
			}
			if cp.Route < 0 || cp.Route > 3 {
				return nil, fmt.Errorf("Switch 音符 %s 检查点 #%d route=%d 非法（只允许 0..3）", n.ID, seq, cp.Route)
			}
			w.u16(float64(i))
			w.u16(float64(seq))
			w.i32(float64(delta))
			w.i32(float64(hit))
			w.i32(float64(cp.Route))
		}
	}

	out := w.buf
	return out, nil
}

func isV20Special(k chart.NoteKind) bool {
	return k == chart.KindBigBang || k == chart.KindSwitch
}

func clampV20Int(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// writeI16 写小端 i16（编码器已有 u16/i32，这里补一个符号安全版本）。
func (w *rbWriter) i16(v int) {
	iv := uint16(int16(v))
	w.buf = append(w.buf, byte(iv), byte(iv>>8))
}
