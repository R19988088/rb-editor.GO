package ui

import "rbeditor/internal/chart"

// Tool 是放置工具栏当前工具。
type Tool string

const (
	ToolSelect  Tool = "select"
	ToolNote    Tool = "note"
	ToolSlide   Tool = "slide"
	ToolBPM     Tool = "bpm"
	ToolReflect Tool = "reflect"
	ToolChain   Tool = "chain"
	ToolSpeed   Tool = "speed"
)

// Quants 是量化按钮顺序（与上游 QUANTS 一致）。
var Quants = []int{2, 3, 4, 6, 8, 12, 16, 24, 32, 64, 128}

// ToolDef 是放置工具按钮。
type ToolDef struct {
	ID    Tool
	Label string
}

// Tools 是放置工具顺序（与上游 TOOLS 一致）。
var Tools = []ToolDef{
	{ToolSelect, "选择"},
	{ToolNote, "音符"},
	{ToolSlide, "Slide"},
	{ToolBPM, "BPM 变化"},
	{ToolReflect, "反射目标"},
	{ToolChain, "Chain"},
	{ToolSpeed, "下落速度"},
}

// Waveform 是预计算的波形包络（与音频层一致，每桶 min/max）。
type Waveform struct {
	Duration float64   `json:"duration"`
	Data     []float64 `json:"data"`
}

// BandAnalysis 是频谱色彩序列（每帧 RGB）。
type BandAnalysis struct {
	Duration   float64 `json:"duration"`
	Frames     int     `json:"frames"`
	HopSeconds float64 `json:"hopSeconds"`
	Color      []int   `json:"color"`
}

// State 是界面渲染所需的全部应用状态（P4 先覆盖主界面静态字段，后续阶段继续扩展）。
type State struct {
	Quant      int
	Difficulty chart.Difficulty
	Tool       Tool
	SongTitle  string
	Dirty      bool

	Place      chart.Placement
	ShowRandom bool
	SplitTop   bool
	Zoom       float64
	ShowGrid   bool

	BPMEvents []chart.BpmEvent
	Meters    []chart.MeterEvent // 拍号分段（原生版新增；空 = 全曲 4/4）
	Notes     []chart.MNote
	Chains    [][]string
	Links     []chart.Link
	EndTime   float64
	FlyTime   float64
	Version   float64
	Selected  []string
	RandSeed  int

	Playing  bool
	Now      float64
	Duration float64
	AudioMS  float64 // 音频原始总长（ms；0 = 无音频）。谱面时间轴总长 Duration = AudioMS − Lead

	Waveform *Waveform
	Spectrum *BandAnalysis

	HitSound   map[chart.Side]bool
	MusicVol   float64
	HitVol     float64
	Rate       float64
	Delay      float64
	Lead     float64 // 当前难度的谱面 offset：谱面时间 0 对应的音频毫秒（默认 1500；与 Delay 叠加为有效音频偏移）
	HasAudio   bool
	CoverData  []byte
}

// DefaultState 返回与网页版空工程默认状态一致的状态。
func DefaultState() State {
	return State{
		Quant:      16,
		Difficulty: chart.Hard,
		Tool:       ToolNote,
		Place: chart.Placement{
			Num:    chart.DEFAULTNUM,
			Den:    chart.DEFAULTDEN,
			Vo:     false, // 默认不勾选「直着下落（VO）」= 普通入场（voFlag 0，有角度）
			Random: false,
		},
		ShowRandom: true,
		SplitTop:   false,
		Zoom:       1,
		ShowGrid:   true,
		FlyTime:    2400,
		Version:    13,
		RandSeed:   1,
		BPMEvents:  []chart.BpmEvent{{Time: 0, Bpm: 150}},
		HitSound:   map[chart.Side]bool{chart.SideRed: true, chart.SideBlue: false},
		MusicVol:   1,
		HitVol:     1,
		Rate:       1,
		Delay: 70,
		Lead:  chart.DefaultOffsetMS,
	}
}
