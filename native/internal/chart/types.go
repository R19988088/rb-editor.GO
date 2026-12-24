// Package chart 移植上游纯逻辑模块：project / placement / notes / selection / boxSelect /
// chainPlan / chainSelect / clipboard / slideEdit / bpmEdit / snap / grid / geometry。
package chart

// Side 是 1P/2P 侧别。
type Side string

const (
	SideRed  Side = "red"
	SideBlue Side = "blue"
)

// Difficulty 是难度名。
type Difficulty string

const (
	Basic   Difficulty = "Basic"
	Medium  Difficulty = "Medium"
	Hard    Difficulty = "Hard"
	Special Difficulty = "Special"
)

// DIFFS 是固定的难度顺序（与上游 DIFFS 一致）。
var DIFFS = []Difficulty{Basic, Medium, Hard, Special}

// NoteKind 是音符类型。
type NoteKind string

const (
	KindNote  NoteKind = "note"
	KindLong  NoteKind = "long"
	KindSlide NoteKind = "slide"
	// KindBigBang / KindSwitch 来自 RBFF v20（IPA libvalanga _vlg_rf_parse）：
	//   type 3 = BigBang（大/小“REFLEC BEAT”横条，position 0/6=big、1/3/5=small）；
	//   type 4 = Switch（黄色 ON 长条，SwitchPath 为 SOP 检查点（hit 时间 + route 0..3））。
	KindBigBang NoteKind = "bigbang"
	KindSwitch  NoteKind = "switch_long"
)

// SwitchPoint 是 RBFF v20 Switch 音符的 SOP 检查点：Time=绝对命中时间(ms)，Route=原始低 2 位路线码 0..3。
type SwitchPoint struct {
	Time  float64 `json:"time"`
	Route int     `json:"route"`
}

// SlidePoint 是 slide 路径节点。
type SlidePoint struct {
	Lane float64 `json:"lane"`
	Time float64 `json:"time"`
}

// NoteRaw 是导入时保留、导出时原样回写的原始字段。
type NoteRaw struct {
	SameTimeReflects int `json:"sameTimeReflects"`
	ExtraFlags       int `json:"extraFlags"`
	// BeatPhase 仅 RBFF v20：音符 body+16 的拍内相位字节（1/48 拍量化，0..47），派生冗余但原样回写。
	BeatPhase int `json:"beatPhase,omitempty"`
	// VoRaw 仅 RBFF v20：非 0/2 的原始 voFlag（语料只出现 1，语义未知），按原值回写。
	VoRaw int `json:"voRaw,omitempty"`
}

// MNote 是编辑器内部的音符模型。可选字段用指针表示「JS 里是否存在该属性」，
// 以便 JSON 序列化时与上游保持同样的字段有无。
type MNote struct {
	ID       string   `json:"id"`
	Side     Side     `json:"side"`
	Lane     float64  `json:"lane"`
	Top      *bool    `json:"top,omitempty"`
	Time     float64  `json:"time"`
	Kind     NoteKind `json:"kind"`
	LongTime *float64 `json:"longTime,omitempty"`
	Sim      *bool    `json:"sim,omitempty"`
	Random   *bool    `json:"random,omitempty"`
	// Vo 对应 voFlag：true = 直着下落（VO，voFlag=2，固定轨、x0=x1）；
	// false/缺省 = 普通入场（voFlag=0，有随机入场角度、可随机轨道）。
	Vo       *bool    `json:"vo,omitempty"`
	Fly      *float64 `json:"fly,omitempty"`
	Plain    *bool    `json:"plain,omitempty"`
	// JustReflec 是金色普通音符标志：官方 chart JSON 字段名为 isJustReflec
	//（v1.2.0 so 解析器把它存入 runtime LiveNote+0x78，buildSceneSnapshot 据此选
	// goldPuck(10) / verticalGoldPuck(22)）。仅普通击打音符有效（非 top / 长按 / 滑条）。
	JustReflec *bool        `json:"isJustReflec,omitempty"`
	SlideTo    *SlidePoint  `json:"slideTo,omitempty"`
	SlidePath  []SlidePoint `json:"slidePath,omitempty"`
	// SwitchPath 仅 KindSwitch 使用：RBFF v20 SOP 检查点（按 seq 升序，Time 为绝对 ms）。
	SwitchPath []SwitchPoint `json:"switchPath,omitempty"`
	Raw        *NoteRaw      `json:"raw,omitempty"`
}

// IsTop 对应 TS 里 !!n.top。
func (n *MNote) IsTop() bool { return n.Top != nil && *n.Top }

// IsRandom 对应 !!n.random。
func (n *MNote) IsRandom() bool { return n.Random != nil && *n.Random }

// IsVo 对应 !!n.vo。
func (n *MNote) IsVo() bool { return n.Vo != nil && *n.Vo }

// IsPlain 对应 !!n.plain。
func (n *MNote) IsPlain() bool { return n.Plain != nil && *n.Plain }

// IsSim 对应 !!n.sim。
func (n *MNote) IsSim() bool { return n.Sim != nil && *n.Sim }

// IsJustReflec 对应 !!n.isJustReflec（金色普通音符）。
func (n *MNote) IsJustReflec() bool {
	if n == nil || n.Kind != KindNote || n.IsTop() {
		return false
	}
	return n.JustReflec != nil && *n.JustReflec
}

// GetLongTime 对应 n.longTime ?? 0。
func (n *MNote) GetLongTime() float64 {
	if n.LongTime == nil {
		return 0
	}
	return *n.LongTime
}

// BpmEvent 是 BPM 事件（也是 snap 的 BpmPoint）。
type BpmEvent struct {
	Time float64 `json:"time"`
	Bpm  float64 `json:"bpm"`
}

// BpmPoint 与 BpmEvent 同构。
type BpmPoint = BpmEvent

// Link 是反射连线。
type Link struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// ChartData 是单个难度的全部可编辑数据。字段顺序与上游接口声明一致。
type ChartData struct {
	Notes     []MNote    `json:"notes"`
	Chains    [][]string `json:"chains"`
	BpmEvents []BpmEvent `json:"bpmEvents"`
	Links     []Link     `json:"links"`
	Version   float64    `json:"version"`
	FlyTime   float64    `json:"flyTime"`
	// Meters 拍号分段（仅工程内使用；.rb 格式没有拍号字段，导出时忽略）。
	Meters []MeterEvent `json:"meters,omitempty"`
	// OffsetMS 是「谱面 offset」：谱面时间 0 对应的音频时间（毫秒）。未设置（nil）= 1500。
	OffsetMS *float64 `json:"offsetMs,omitempty"`
}

// Bool 返回 bool 指针（构造 MNote 可选字段用）。
func Bool(v bool) *bool { return &v }

// Num 返回 float64 指针。
func Num(v float64) *float64 { return &v }
