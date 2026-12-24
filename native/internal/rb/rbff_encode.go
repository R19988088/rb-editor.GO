package rb

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"rbeditor/internal/chart"
)

const (
	maxNotes = 0xffff
	maxU16   = 0xffff
)

var rbffMagic = []byte{0x52, 0x42, 0x46, 0x46}

func jsRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	if x < 0 && x >= -0.5 {
		return math.Copysign(0, -1)
	}
	return math.Floor(x + 0.5)
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type rbWriter struct {
	buf []byte
}

func (w *rbWriter) bytes(b []byte) { w.buf = append(w.buf, b...) }
func (w *rbWriter) u8(v float64)   { w.buf = append(w.buf, byte(uint32(int64(math.Trunc(v))))) }
func (w *rbWriter) u16(v float64) {
	iv := uint32(int64(math.Trunc(v)))
	w.buf = append(w.buf, byte(iv), byte(iv>>8))
}
func (w *rbWriter) u32(v uint32) {
	w.buf = append(w.buf, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}
func (w *rbWriter) i32(v float64) {
	var iv int64
	if v < 0 {
		iv = int64(math.Trunc(v)) + 0x100000000
	} else {
		iv = int64(math.Trunc(v))
	}
	w.u32(uint32(iv))
}
func (w *rbWriter) f32(v float64) {
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], math.Float32bits(float32(v)))
	w.bytes(tmp[:])
}
func (w *rbWriter) zeros(n int) {
	for i := 0; i < n; i++ {
		w.buf = append(w.buf, 0)
	}
}

type rbSlideOut struct {
	number, seg, lane, time, fly int
}

// EncodeRbff 把编辑器的 ChartData 编码成 RBFF 二进制（对齐 rbffEncode.ts）。
// 含 v20 新音符（BigBang / Switch）或 c.Version >= 20 时转交 encodeRbffV20。
func EncodeRbff(c *chart.ChartData, endTime float64) ([]byte, error) {
	needV20 := c.Version >= 20
	if !needV20 {
		for i := range c.Notes {
			if isV20Special(c.Notes[i].Kind) {
				needV20 = true
				break
			}
		}
	}
	if needV20 {
		return encodeRbffV20(c, endTime)
	}
	notes := make([]chart.MNote, len(c.Notes))
	copy(notes, c.Notes)
	sort.SliceStable(notes, func(a, b int) bool { return notes[a].Time < notes[b].Time })
	if len(notes) > maxNotes {
		return nil, fmt.Errorf("音符数量超过 %d（当前 %d），客户端格式放不下", maxNotes, len(notes))
	}
	indexOf := make(map[string]int, len(notes))
	for i := range notes {
		indexOf[notes[i].ID] = i
	}

	slides := []rbSlideOut{}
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
		reflectOf[from] = append(reflectOf[from], to)
		if _, has := fromOf[to]; !has {
			fromOf[to] = from
		}
	}

	w := &rbWriter{buf: make([]byte, 0, 1024)}
	bpm0 := 150.0
	if len(c.BpmEvents) > 0 && c.BpmEvents[0].Bpm != 0 {
		bpm0 = c.BpmEvents[0].Bpm
	}
	hasSlide := false
	for i := range notes {
		if notes[i].Kind == chart.KindSlide {
			hasSlide = true
			break
		}
	}
	version := 13.0
	if c.Version != 0 {
		version = c.Version
	}
	// 版本 6/7 是 32 字节头 + 40 字节定长记录的旧布局，本编码器只产出现代布局，
	// 若沿用旧版本号会写出「版本号与内容不一致」的包（重新导入即解析不出谱面），
	// 因此导出时统一升到 13。
	if version < 12 {
		version = 13
	}
	if hasSlide && 14 > version {
		version = 14
	}

	// 头（44 字节）
	w.bytes(rbffMagic)
	w.u32(uint32(int64(version)))
	w.zeros(8)
	w.f32(bpm0)
	w.i32(jsRound(endTime))
	w.i32(0)
	bpmCount := 0
	for _, b := range c.BpmEvents {
		if b.Time > 0 && b.Bpm > 0 {
			bpmCount++
		}
	}
	freeCount := 0
	for i := range notes {
		if jsRound(notes[i].Time)-float64(flyOf(&notes[i])) < 1 {
			freeCount++
		}
	}
	w.u16(float64(len(notes)))
	w.u16(float64(bpmCount))
	w.u16(float64(freeCount))
	w.zeros(2)
	slideCountAt := len(w.buf)
	w.u32(0)
	w.zeros(4)

	// 音符记录
	for i := range notes {
		n := &notes[i]
		fly := flyOf(n)
		hit := jsRound(n.Time)
		spawn := hit - float64(fly)
		reflect := reflectOf[i]
		isSlide := n.Kind == chart.KindSlide
		typ := 0
		if isSlide {
			typ = 2
		} else if n.Kind == chart.KindLong {
			typ = 1
		}
		pos := n.Lane
		if isSlide {
			pos = n.Lane
		} else if n.IsRandom() {
			pos = 0xffff
		}

		w.i32(spawn)
		w.u32(uint32(fly))
		w.u16(float64(i))
		fromNote := 0xffff
		if f, ok := fromOf[i]; ok {
			fromNote = f
		}
		w.u16(float64(fromNote))
		w.u16(float64(len(reflect)))
		for _, r := range reflect {
			w.u16(float64(r))
		}
		same := 0
		extra := 0
		if n.Raw != nil {
			same = n.Raw.SameTimeReflects
			extra = n.Raw.ExtraFlags
		}
		w.u8(float64(same))
		if n.Side == chart.SideRed {
			w.u8(0)
		} else {
			w.u8(1)
		}
		if n.IsTop() {
			w.u8(1)
		} else {
			w.u8(0)
		}
		w.u8(float64(typ))
		if n.Kind == chart.KindLong {
			w.u16(clampF(jsRound(n.GetLongTime()), 0, maxU16))
		} else {
			w.u16(0)
		}
		w.u16(clampF(pos, 0, maxU16))
		if n.IsVo() {
			w.u16(2)
		} else {
			w.u16(0)
		}
		w.u16(0)

		last, hasLast := chainLast[i]
		next, hasNext := chainNext[i]
		inChain := hasLast || hasNext
		flags := 0x14 | extra
		if inChain {
			flags |= 0x08
		}
		if len(reflect) > 0 || n.IsJustReflec() {
			flags |= 0x20
		}
		if n.IsPlain() {
			flags |= 0x01
		}
		w.u32(uint32(flags))
		w.u8(0)
		w.u8(0)
		w.u16(0)
		w.u32(0)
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

		if isSlide && len(n.SlidePath) > 1 {
			for k := 1; k < len(n.SlidePath); k++ {
				p := n.SlidePath[k]
				slides = append(slides, rbSlideOut{
					number: i,
					seg:    k - 1,
					lane:   int(math.Trunc(p.Lane)),
					time:   int(jsRound(p.Time - float64(fly))),
					fly:    fly,
				})
			}
		}
	}

	// BPM 事件
	for _, ev := range c.BpmEvents {
		if ev.Time <= 0 || !(ev.Bpm > 0) {
			continue
		}
		w.zeros(4)
		w.i32(jsRound(ev.Time))
		w.zeros(8)
		w.f32(ev.Bpm)
		w.zeros(16)
	}

	// slide 表
	for _, s := range slides {
		w.u16(float64(s.number))
		w.u16(float64(s.seg))
		w.u8(float64(s.lane))
		w.zeros(3)
		w.i32(float64(s.time))
		w.u16(float64(s.fly))
		w.zeros(2)
	}

	out := w.buf
	binary.LittleEndian.PutUint16(out[slideCountAt:], uint16(len(slides)))
	return out, nil
}
