package rb

import (
	"sort"

	"rbeditor/internal/chart"
)

// 6 代（rbsim）随机轨分配：CRandomDestAreaMaker + xorshift128(CRandom)。
//
// 与 APK 5 代 y1.y0.a()（按 650/500/150/117/220/116ms 阈值与 7 轨掩码抽签）不同，
// 原版 6 代由 rbsim/internal/rbsim/rng.go + runtime.go build() 在**全谱数组顺序**上：
//  1. 为每颗音符建冲突窗口 Dur154（长按/开关/链尾）与 7 轨 Mask（固定轨只允许自身，
//     随机轨则按同侧冲突区间计算可用轨）；
//  2. 用同一个 AreaMaker（7 区 occupancy，xorshift128 洗牌）依次处理：
//     链成员继承链首 FinalSlot；TOP 音符按 Position 0/1/2 预留 0/3/6 区；其余
//     Select 返回 0..6 的最终屏幕轨（rbsim FinalSlot = lane+9）。
//
// 本文件只负责“选轨”部分，输入由调用方从 RbChart（导入）或编辑器音符（演示）映射。

type areaNote struct {
	startFrames     int
	flyFrames       int
	loLFrames       int
	kind            int // 0 Tap / 1 Long / 3 Slide(BigBang) / 4 SwitchLong
	top             bool
	topPos          int
	lane160         int // 主轨归一化槽（0..9 或负数随机轨）；Top 不使用
	side            int // 0 红 / 1 蓝（rbsim playerIndex）
	chained         bool
	chainRoot       int // notes 下标；-1 = 非链成员
	chainNext       int // notes 下标；-1 = 无
	switchLastDelta int // SwitchLong 末检查点命中时刻 − 音符命中时刻（ms）
}

// AreaNote 是 6 代 rbsim AreaMaker 单颗音符输入（详见 areaNote 说明）。
type AreaNote struct {
	StartFrames       int
	FlyFrames         int
	LoLFrames         int
	Kind              int
	Top               bool
	TopPos            int
	Lane160           int
	Side              int
	Chained           bool
	ChainRoot         int
	ChainNext         int
	SwitchLastDeltaMs int
}

// AreaFramesFromMillis 与原版 rbsim.FramesFromMillis 一致：60fps，向零截断。
func AreaFramesFromMillis(ms int64) int {
	return int(float64(ms) * 60.0 / 1000.0)
}

func areaTailOffset(top bool) int {
	if top {
		return 7
	}
	return 9
}

var areaTopLane184 = [3]int{7, 8, 9}
var areaTopLongMask = [3]int{0, 3, 6}

type areaInterval struct{ start, end int }

type areaState struct {
	start [3]int
	end   [3]int
}

const areaEmpty = -99999

func newAreaState() areaState {
	return areaState{
		start: [3]int{areaEmpty, areaEmpty, areaEmpty},
		end:   [3]int{areaEmpty, areaEmpty, areaEmpty},
	}
}

func (a *areaState) update(pair, start, end int) {
	if start < a.end[pair] {
		if a.end[pair] < end {
			a.end[pair] = end
		}
	} else {
		a.start[pair] = start
		a.end[pair] = end
	}
}

// areaRng 是原版 CRandom：xorshift128。
type areaRng struct {
	state [4]uint32
}

func newAreaRng(seed uint32) *areaRng {
	x := seed
	var st [4]uint32
	for i := range st {
		x = ((x >> 30) ^ x) * 0x6C078965
		x += uint32(i)
		st[i] = x
	}
	return &areaRng{state: st}
}

func (r *areaRng) nextU32() uint32 {
	x, y, z, w := r.state[0], r.state[1], r.state[2], r.state[3]
	t := x ^ (x << 11)
	out := w ^ (w >> 19) ^ t ^ (t >> 8)
	r.state = [4]uint32{y, z, w, out}
	return out
}

func (r *areaRng) below(n uint32) uint32 {
	return (r.nextU32() & 0x7FFFFFFF) % n
}

func (r *areaRng) shuffle(bucket []int) {
	for i := 1; i < len(bucket); i++ {
		j := int(r.below(uint32(i + 1)))
		bucket[i], bucket[j] = bucket[j], bucket[i]
	}
}

// areaMaker 是原版 CRandomDestAreaMaker（7 条主轨 × 2 侧占用状态）。
type areaMaker struct {
	rng   *areaRng
	areas int
	sides [2][7]areaState
}

func newAreaMaker(seed uint32, areas int) *areaMaker {
	if areas > 7 {
		areas = 7
	}
	m := &areaMaker{rng: newAreaRng(seed), areas: areas}
	for s := 0; s < 2; s++ {
		for i := 0; i < 7; i++ {
			m.sides[s][i] = newAreaState()
		}
	}
	return m
}

// selectLane 与原版 CRandomDestAreaMaker::Select 逐句一致：
// 车道分 3 类（0 空闲、1 邻道保护/冷却区、2 本车道刚用过），从 0→2 找首个
// 含 mask 允许车道的桶，整桶洗牌后取首个允许项，并回写占用/冷却区间。
func (m *areaMaker) selectLane(dur, arrival, side int, mask *[10]bool) int {
	if dur <= 0 {
		return -1
	}
	end := arrival + dur
	for a := 0; a < m.areas; a++ {
		for k := 0; k < 3; k++ {
			if m.sides[side][a].end[k] < arrival {
				m.sides[side][a].start[k] = areaEmpty
				m.sides[side][a].end[k] = areaEmpty
			}
		}
	}
	var buckets [3][]int
	for i := 0; i < m.areas; i++ {
		a := &m.sides[side][i]
		class := 0
		if arrival <= a.end[1] && a.start[1] <= end {
			class = 1
		}
		if arrival <= a.end[2] && a.start[2] <= end {
			class = 2
		}
		buckets[class] = append(buckets[class], i)
	}
	for b := 0; b < 3; b++ {
		bucket := buckets[b]
		if len(bucket) == 0 {
			continue
		}
		ok := false
		for _, lane := range bucket {
			if mask[areaMinInt(lane, 9)] {
				ok = true
				break
			}
		}
		if !ok {
			continue
		}
		m.rng.shuffle(bucket)
		chosen := bucket[0]
		for _, lane := range bucket {
			if mask[areaMinInt(lane, 9)] {
				chosen = lane
				break
			}
		}
		a := &m.sides[side][chosen]
		a.update(2, arrival, end)
		if chosen > 0 {
			m.sides[side][chosen-1].update(1, arrival, end)
		}
		if chosen+1 < m.areas {
			m.sides[side][chosen+1].update(1, arrival, end)
		}
		m.sides[side][chosen].update(1, end, end+30)
		return chosen
	}
	return 0
}

func (m *areaMaker) reserve(pos, start, dur, side int, adjacent bool) {
	if pos < 0 || pos > 2 {
		return
	}
	areaIndex := pos * 3
	if areaIndex >= m.areas {
		return
	}
	end := start + dur
	m.sides[side][areaIndex].update(1, start, end)
	if adjacent {
		if areaIndex > 0 {
			m.sides[side][areaIndex-1].update(1, start, end)
		}
		if areaIndex+1 < m.areas {
			m.sides[side][areaIndex+1].update(1, start, end)
		}
	}
}

func areaMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// AssignAreaMakerLanes 复刻 rbsim build() 循环 1（+0x168）的选轨：
// 输入 notes 必须已按光谱面数组顺序（导出后 = 命中时间稳定排序）排列；
// 返回每颗音符的最终屏幕轨 lane 0..6（= rbsim FinalSlot−9），Top 与链成员继承情况返回 -1/链首值。
func AssignAreaMakerLanes(notes []AreaNote, seed uint32) []int {
	n := len(notes)
	if n == 0 {
		return nil
	}
	an := make([]areaNote, n)
	for i, in := range notes {
		an[i] = areaNote{
			startFrames: in.StartFrames, flyFrames: in.FlyFrames, loLFrames: in.LoLFrames,
			kind: in.Kind, top: in.Top, topPos: in.TopPos, lane160: in.Lane160,
			side: in.Side & 1, chained: in.Chained, chainRoot: in.ChainRoot,
			chainNext: in.ChainNext, switchLastDelta: in.SwitchLastDeltaMs,
		}
	}
	arrival := make([]int, n)
	for i := range an {
		arrival[i] = an[i].startFrames + an[i].flyFrames
	}

	// ---- +0x154 冲突窗口 Dur154 ----
	dur := make([]int, n)
	for i := range an {
		note := &an[i]
		var d int
		switch note.kind {
		case 1: // Long
			d = note.loLFrames + areaTailOffset(note.top)
		case 4: // SwitchLong：末检查点到音符的命中时差（帧）+ 尾偏移
			base := 0
			if note.switchLastDelta != 0 {
				base = AreaFramesFromMillis(int64(note.switchLastDelta))
			}
			d = base + areaTailOffset(note.top)
		default:
			if !note.chained {
				d = 7
			} else if note.chainRoot < 0 {
				cur := i
				for steps := 0; steps < 64; steps++ {
					nx := an[cur].chainNext
					if nx < 0 || nx >= n {
						break
					}
					cur = nx
				}
				delta := (an[cur].flyFrames - note.flyFrames) + an[cur].startFrames - note.startFrames
				if an[cur].kind == 1 {
					d = delta + an[cur].loLFrames + areaTailOffset(note.top)
				} else {
					d = delta + 7
				}
			} else {
				d = 0
			}
		}
		dur[i] = d
	}

	// ---- +0x184 与 7 轨 Mask ----
	var masks [][10]bool
	masks = make([][10]bool, n)
	var conflicts [2][7][]areaInterval
	laneAfter := make([]int, n) // slide 重映射后的 Lane160
	for i := range an {
		note := &an[i]
		lane := note.lane160
		minTopPos := 0
		if note.top {
			topPos := note.topPos
			if topPos < 0 {
				topPos = 0
			}
			if topPos > 2 {
				topPos = 2
			}
			minTopPos = topPos
			lane = areaTopLane184[topPos]
		} else if note.kind == 3 {
			// rbsim 对 type3（BigBang/Slide）做槽位重映射（runtime.go parse 循环）。
			var mapped int
			switch lane {
			case 0:
				mapped = 1
			case 1, 2:
				mapped = 1
			case 3:
				mapped = 3
			case 4, 5:
				mapped = 5
			case 6:
				mapped = 5
			default:
				mapped = 3
			}
			lane = mapped
		}
		laneAfter[i] = lane
		if lane >= 0 && lane < 10 {
			masks[i][lane] = true
		}
		blocked := lane
		if note.top && note.kind == 1 { // TOP 长按阻挡 Top 对应主轨
			blocked = areaTopLongMask[minTopPos]
		}
		if blocked >= 0 && blocked < 7 {
			side := note.side
			conflicts[side][blocked] = append(conflicts[side][blocked],
				areaInterval{start: arrival[i], end: arrival[i] + dur[i]})
		}
	}
	for s := 0; s < 2; s++ {
		for lane := 0; lane < 7; lane++ {
			list := conflicts[s][lane]
			sort.SliceStable(list, func(a, b int) bool { return list[a].start < list[b].start })
			latest := -1 << 30
			for k := range list {
				if list[k].end > latest {
					latest = list[k].end
				}
				list[k].end = latest
			}
			conflicts[s][lane] = list
		}
	}
	for i := range an {
		note := &an[i]
		slot := laneAfter[i]
		if note.top || uint32(slot) <= 9 || note.chainRoot >= 0 {
			continue
		}
		arr := arrival[i]
		end := arr + dur[i]
		side := note.side
		for lane := 0; lane < 7; lane++ {
			list := conflicts[side][lane]
			lo, hi := 0, len(list)
			for lo < hi {
				mid := (lo + hi) / 2
				if list[mid].start < end {
					lo = mid + 1
				} else {
					hi = mid
				}
			}
			masks[i][lane] = lo == 0 || list[lo-1].end <= arr
		}
	}

	// ---- 循环 1：AreaMaker 选轨 ----
	maker := newAreaMaker(seed, 7)
	out := make([]int, n)
	for i := range out {
		out[i] = -1
	}
	for i := range an {
		note := &an[i]
		if note.chainRoot >= 0 {
			// rbsim：链成员直接复制链首 FinalSlot，不消耗 RNG、不更新区域。
			continue
		}
		if note.top {
			pos := note.topPos
			if pos < 0 {
				pos = 0
			}
			if pos > 2 {
				pos = 2
			}
			maker.reserve(pos, arrival[i], dur[i], note.side, false)
			continue
		}
		lane := maker.selectLane(dur[i], arrival[i], note.side, &masks[i])
		if lane >= 0 {
			out[i] = lane
		} else {
			out[i] = 0 // 与 rbsim FinalSlot=8 的兜底位置对应
		}
	}
	// 链成员继承链首（允许链首排在成员之后：统一在首轮结束后回填）。
	for i := range an {
		if an[i].chainRoot < 0 {
			continue
		}
		root := an[i].chainRoot
		seen := 0
		for root >= 0 && root < n && an[root].chainRoot >= 0 && seen < 64 {
			root = an[root].chainRoot
			seen++
		}
		if root >= 0 && root < n {
			out[i] = out[root]
		}
	}
	return out
}

// areaNormalizedSlot 是 rbsim normalizedSlot(position)：特殊码 −1/−2→−2、−3→−4、−4→−3，
// 其余取低 16 位后查 slotMap（0..6 镜像成 6..0，7..9→9..7）。
func areaNormalizedSlot(v int) int {
	switch v {
	case -2, -1:
		return -2
	case -3:
		return -4
	case -4:
		return -3
	}
	idx := v & 0xffff
	if idx > 9 {
		idx = 0
	}
	return [10]int{6, 5, 4, 3, 2, 1, 0, 9, 8, 7}[idx]
}

// areaNotesFromRbChart 把解析后的 v20 RBFF 映射成 AreaMaker 输入（与 rbsim build() 解析段一致）。
func areaNotesFromRbChart(c *RbChart) []AreaNote {
	n := len(c.Notes)
	an := make([]AreaNote, n)
	cpLastSeq := make(map[int]int, n)
	cpLastTime := make(map[int]int, n)
	for _, cp := range c.SwitchCP {
		if cur, ok := cpLastSeq[cp.Parent]; !ok || cp.Seq > cur {
			cpLastSeq[cp.Parent] = cp.Seq
			cpLastTime[cp.Parent] = cp.Time
		}
	}
	for i := range c.Notes {
		rn := &c.Notes[i]
		sf := AreaFramesFromMillis(int64(rn.StartTime))
		if sf < -150 {
			sf = -150
		}
		ff := AreaFramesFromMillis(int64(rn.FlyTime))
		lf := AreaFramesFromMillis(int64(rn.LongTime))
		kind := 0
		switch rn.Type {
		case 0:
			kind = 0
		case 1:
			kind = 1
		case 3:
			kind = 3
		case 4:
			kind = 4
		}
		top := rn.IsTop == 1
		topPos := rn.Position
		if topPos < 0 {
			topPos = 0
		}
		if topPos > 2 {
			topPos = 2
		}
		lane160 := areaNormalizedSlot(rn.Position)
		if top {
			lane160 = rn.Position + 7
		}
		root, next := -1, -1
		if rn.Chain != nil {
			if rn.Chain.Last != 0xffff && rn.Chain.Last >= 0 && rn.Chain.Last < n {
				root = rn.Chain.Last
			}
			if rn.Chain.Next != 0xffff && rn.Chain.Next >= 0 && rn.Chain.Next < n {
				next = rn.Chain.Next
			}
		}
		delta := 0
		if kind == 4 {
			if tt, ok := cpLastTime[rn.Number]; ok {
				delta = tt - rn.HitTime
			}
		}
		an[i] = AreaNote{
			StartFrames: sf, FlyFrames: ff, LoLFrames: lf, Kind: kind,
			Top: top, TopPos: topPos, Lane160: lane160, Side: rn.Color & 1,
			Chained: rn.Flags&0x08 != 0, ChainRoot: root, ChainNext: next,
			SwitchLastDeltaMs: delta,
		}
	}
	return an
}

// AssignAreaMakerRandomLanes 把 v20 谱面的随机轨用 rbsim AreaMaker 结果填入编辑器 Lane：
// 固定轨与链里带明确 position 的成员保持原值（编辑器无损回写原谱），仅 Random 音符改为
// 6−选中 lane 对应的 RBFF position（原版 Position 0..6 从右数）。
// 注意：Random 字段保持 true，导出时编码器仍写回随机码（-1）。
func AssignAreaMakerRandomLanes(c *RbChart, notes []chart.MNote, seed int) []chart.MNote {
	out := make([]chart.MNote, len(notes))
	copy(out, notes)
	lanes := AssignAreaMakerLanes(areaNotesFromRbChart(c), uint32(seed))
	for i := range out {
		if out[i].IsTop() {
			out[i].Random = chart.Bool(false)
			continue
		}
		if !out[i].IsRandom() || i >= len(lanes) || lanes[i] < 0 {
			continue
		}
		out[i].Lane = float64(6 - lanes[i])
	}
	return out
}