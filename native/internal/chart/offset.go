package chart

import "math"

// 谱面 offset（原生版新增）：音符区域起点（判定线）距舞台底部的高度（CSS 逻辑像素）。
//
// 这是纯显示/布局参数：改它只会让编辑器里的音符、网格、BPM 线、判定线一起上下移动，
// 音频播放位置与导出 .rb 的时间完全不受影响（音频固定提前量见 audio.ClientLeadMS = 1500）。
// 每个难度各存一份（ChartData.NoteOffset），缺省 62（等于旧版固定 judgeY = hState − 62）。
const (
	// DefaultNoteOffset 是未设置时的音符区域起点高度（px）。
	DefaultNoteOffset = 62.0
	// MinNoteOffset 是可调下限（px）：判定线离舞台底部至少留 24px，仍完整可见。
	MinNoteOffset = 24.0
	// MaxNoteOffset 是可调上限（px）：最小窗口（1000×640）下判定线仍落在舞台头下方。
	MaxNoteOffset = 420.0
)

// ClampNoteOffset 把音符区域起点高度规整到 [MinNoteOffset, MaxNoteOffset] 并取整到 1px。
func ClampNoteOffset(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return DefaultNoteOffset
	}
	if v < MinNoteOffset {
		return MinNoteOffset
	}
	if v > MaxNoteOffset {
		return MaxNoteOffset
	}
	return math.Round(v)
}

// NoteOffsetOf 返回谱面的音符区域起点高度（px）；未设置时返回默认 62。
func NoteOffsetOf(c *ChartData) float64 {
	if c == nil || c.NoteOffset == nil {
		return DefaultNoteOffset
	}
	v := *c.NoteOffset
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return DefaultNoteOffset
	}
	return ClampNoteOffset(v)
}
