package chart

import (
	"math"
)

// 放置参数：下落时间（分数形式 n/d）/ 入场（voFlag）/ 随机轨道。
// Vo=true 表示勾选「直着下落（VO）」：voFlag=2，竖直直落、固定轨；
// Vo=false 表示普通入场：voFlag=0，有随机入场角度，可开随机轨道。
type Placement struct {
	Num        float64 `json:"num"`
	Den        float64 `json:"den"`
	Vo         bool    `json:"vo"`
	Random     bool    `json:"random"`
	JustReflec bool    `json:"justReflec"`
}

// PlacementPatch 是工具栏对放置参数的一次改动（nil 字段 = 未改动）。
type PlacementPatch struct {
	Num        *float64 `json:"num,omitempty"`
	Den        *float64 `json:"den,omitempty"`
	Vo         *bool    `json:"vo,omitempty"`
	Random     *bool    `json:"random,omitempty"`
	JustReflec *bool    `json:"justReflec,omitempty"`
}

const (
	DEFAULTNUM    = 5.0
	DEFAULTDEN    = 4.0
	MINNUM        = 1.0
	MAXNUM        = 999.0
	MINDEN        = 1.0
	MAXDEN        = 64.0
	SPEEDDRAGPX   = 40.0
	SPEEDDRAGSTEP = 0.5
)

// SpeedDens 是分音下拉框的可选分母。
var SpeedDens = []float64{3, 4, 6, 8, 16}

var denCandidates = []float64{4, 8, 16, 32, 64}

// MsPerBeat 是一拍的毫秒数（BPM 非法时按 150）。
func MsPerBeat(bpm float64) float64 {
	if bpm > 0 {
		return 60000 / bpm
	}
	return 60000 / 150
}

// BeatsToMs 拍数 → 下落时间（毫秒，至少 1ms）。
func BeatsToMs(beats, bpm float64) float64 {
	return math.Max(1, jsRound(beats*MsPerBeat(bpm)))
}

// MsToBeats 毫秒 → 拍数。
func MsToBeats(ms, bpm float64) float64 {
	return ms / MsPerBeat(bpm)
}

// FractionToBeats n 个 1/d 音符 = n × 4/d 拍。
func FractionToBeats(num, den float64) float64 {
	if den > 0 {
		return (num * 4) / den
	}
	return 0
}

// FractionToMs 分数形式的下落时间 → 毫秒。
func FractionToMs(num, den, bpm float64) float64 {
	return BeatsToMs(FractionToBeats(num, den), bpm)
}

// Fraction 是分数形式的结果。
type Fraction struct {
	Num float64 `json:"num"`
	Den float64 `json:"den"`
}

// BeatsToFraction 拍数 → 分数：优先用给定分母；否则在 4/8/16/32/64 里找能让分子成整数的。
func BeatsToFraction(beats float64, den *float64) Fraction {
	if den != nil && *den > 0 {
		return Fraction{Num: round3((beats * *den) / 4), Den: *den}
	}
	for _, d := range denCandidates {
		raw := (beats * d) / 4
		if math.Abs(raw-jsRound(raw)) < 1e-6 {
			return Fraction{Num: jsRound(raw), Den: d}
		}
	}
	return Fraction{Num: round3(beats), Den: 4}
}

// NoteSpeed 是一颗音符的下落时间（拍 / 毫秒 / 分数）。
type NoteSpeed struct {
	Num   float64
	Den   float64
	Beats float64
	Ms    float64
}

// SpeedOfNote 一颗音符的下落时间；BPM 取 hit 时刻；den 为当前分音（nil 自动推断）。
func SpeedOfNote(time float64, fly *float64, events []BpmEvent, fallbackFly float64, den *float64) NoteSpeed {
	bpm := BpmAt(events, time)
	ms := fallbackFly
	if fly != nil {
		ms = *fly
	}
	beats := MsToBeats(ms, bpm)
	f := BeatsToFraction(beats, den)
	return NoteSpeed{Num: f.Num, Den: f.Den, Beats: beats, Ms: ms}
}

// FormatNum 显示用数字格式：整数直接显示，小数最多两位。
func FormatNum(v float64) string {
	if !math.IsNaN(v) && !math.IsInf(v, 0) && math.Trunc(v) == v {
		return formatJSNumber(v)
	}
	return formatJSNumber(jsRound(v*100) / 100)
}

// SpeedLabel 球速标签：只显示当前分音下的分子。
func SpeedLabel(num float64) string {
	return FormatNum(num)
}

// SpeedDragSteps 拖动位移 → 档数。
func SpeedDragSteps(dx, dy float64) float64 {
	return math.Trunc((dx - dy) / SPEEDDRAGPX)
}

// SpeedNumAfterDrag 按拖动位移计算新的绿字分子（不低于 0.5；原本更小时以原值为下限）。
func SpeedNumAfterDrag(baseNum, dx, dy float64) float64 {
	steps := SpeedDragSteps(dx, dy)
	if steps == 0 {
		return baseNum
	}
	minV := math.Min(SPEEDDRAGSTEP, baseNum)
	return math.Max(minV, round3(baseNum+steps*SPEEDDRAGSTEP))
}

// NormalizePlacement 随机为真时强制普通入场（Vo=false，voFlag=0）。
func NormalizePlacement(p Placement) Placement {
	if !p.Random || !p.Vo {
		return p
	}
	p.Vo = false
	return p
}

// PatchPlacement 把工具栏的一次改动应用到放置参数（保持 VO 直着下落与随机互斥）。
func PatchPlacement(p Placement, patch PlacementPatch) Placement {
	next := p
	if patch.Num != nil {
		next.Num = *patch.Num
	}
	if patch.Den != nil {
		next.Den = *patch.Den
	}
	if patch.Vo != nil {
		next.Vo = *patch.Vo
	}
	if patch.Random != nil {
		next.Random = *patch.Random
		if *patch.Random {
			next.JustReflec = false
		}
	}
	if patch.JustReflec != nil {
		next.JustReflec = *patch.JustReflec
		if *patch.JustReflec {
			// 金色 JustReflec 不能与随机轨道同时开启。
			next.Random = false
		}
	}
	if patch.Den != nil && patch.Num == nil && p.Den > 0 && *patch.Den > 0 {
		next.Num = round3((p.Num * *patch.Den) / p.Den)
	}
	// 用户勾上「直着下落（VO）」时，随机必须一起关掉
	if patch.Vo != nil && *patch.Vo {
		next.Random = false
	}
	// 用户勾上「随机」时，入场自动切成普通入场（voFlag 0）
	if next.Random {
		next.Vo = false
	}
	return next
}

// RandomEnabled 上排音符不允许随机；随机也只对普通入场（Vo=false，voFlag 0）生效。
func RandomEnabled(p Placement, top bool) bool {
	return p.Random && !p.Vo && !top
}

// NotePlacementPatch 是对音符应用放置改动的补丁。
type NotePlacementPatch struct {
	Vo         *bool
	Random     *bool
	JustReflec *bool
}

// ApplyPlacementToNote 对已选音符应用同一条规则（返回副本；没有相关字段时原样返回）。
func ApplyPlacementToNote(note MNote, patch NotePlacementPatch) MNote {
	if patch.Vo == nil && patch.Random == nil && patch.JustReflec == nil {
		return note
	}
	next := note
	if patch.Vo != nil {
		next.Vo = Bool(*patch.Vo)
	}
	if patch.Random != nil {
		next.Random = Bool(*patch.Random)
		if *patch.Random {
			next.JustReflec = Bool(false)
		}
	}
	if patch.JustReflec != nil {
		next.JustReflec = Bool(*patch.JustReflec)
		if *patch.JustReflec {
			next.Random = Bool(false)
		}
	}
	if patch.Vo != nil && *patch.Vo {
		next.Random = Bool(false)
	}
	if next.IsRandom() && next.IsTop() {
		next.Random = Bool(false)
	}
	if next.IsRandom() {
		next.Vo = Bool(false)
	}
	if !next.IsJustReflec() {
		// 长按 / 滑条 / 上排音符没有 JustReflec 语义，避免残留脏标志。
		next.JustReflec = nil
	}
	return next
}
