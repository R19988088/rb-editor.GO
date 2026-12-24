package audio

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// 负的有效偏移（谱面 0 对应音频 0 之前）：BGM 必须静音预卷后再从音频 0 起播，
// 而不是把 source 夹到 0 提前起播导致整段音频错位。
func TestNegativeTotalOffsetPreRollsSilence(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, false)
	e.SetLead(0)
	e.SetDelay(-500) // 有效偏移 -500ms
	e.SetAudio(PrepareDecoded(dec))
	e.SetHitSound(chart.SideSound{})
	e.Seek(0)
	e.Play()

	// 20ms 输出预缓冲：尚未到 BGM 起播帧
	pre := e.testRender(960)
	for i, v := range pre {
		if v != 0 {
			t.Fatalf("prebuffer[%d]=%v want 0", i, v)
		}
	}
	// 接下来 500ms：预卷静音
	delayBlock := e.testRender(24000)
	for i, v := range delayBlock {
		if v != 0 {
			t.Fatalf("pre-roll[%d]=%v want 0", i, v)
		}
	}
	fr := e.testRender(2)
	if math.Abs(float64(fr[0]-dec.Channels[0][0])) > 1e-5 || math.Abs(float64(fr[2]-dec.Channels[0][1])) > 1e-5 {
		t.Fatalf("BGM 应在预卷 500ms 后从音频 0 起播: got %v,%v want %v,%v",
			fr[0], fr[2], dec.Channels[0][0], dec.Channels[0][1])
	}
}

// 负偏移预卷时，打击音调度仍锚定谱面时钟（不能跟着 BGM 延迟 500ms）。
func TestNegativeOffsetSchedulerNotDelayed(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, false)
	for i := range dec.Channels {
		for j := range dec.Channels[i] {
			dec.Channels[i][j] = 0
		}
	}
	e.SetLead(0)
	e.SetDelay(-500)
	e.SetAudio(PrepareDecoded(dec))
	e.SetNotes([]chart.MNote{{ID: "n", Side: chart.SideRed, Time: 500, Kind: chart.KindNote}})
	e.SetHitSound(chart.SideSound{Red: true})
	e.Seek(0)
	e.Play()

	out := e.testRender(960 + 24000 + 4)
	own := e.clickOwn
	const wantFrame = 960 + 24000 // 谱面 500ms
	if math.Abs(float64(out[wantFrame*2]-own[0])) > 1e-5 {
		t.Fatalf("打击音应在谱面 500ms 响（frame %d）: got %v want %v", wantFrame, out[wantFrame*2], own[0])
	}
	// 预卷期间不应提前响
	for f := 0; f < wantFrame-1; f++ {
		if out[f*2] != 0 {
			t.Fatalf("frame %d 提前出现打击音 %v", f, out[f*2])
		}
	}
}

// 方向键 Nudge / 滚轮 ScrollTo 允许滚到 offset 之前的音频区，但不能越过音频 0。
func TestScrollAndNudgeAllowPreOffset(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, false)
	e.SetAudio(PrepareDecoded(dec))
	e.SetLead(1500)
	e.SetDelay(70)
	e.ScrollTo(-99999)
	if got := e.NowMS(); math.Abs(got-(-1570)) > 1e-6 {
		t.Fatalf("ScrollTo 应钳到 -(lead+delay)=-1570，got %v", got)
	}
	e.ScrollTo(-500)
	if got := e.NowMS(); math.Abs(got-(-500)) > 1e-6 {
		t.Fatalf("ScrollTo 应允许 offset 之前位置，got %v", got)
	}
	e.Nudge(-99999)
	if got := e.NowMS(); math.Abs(got-(-1570)) > 1e-6 {
		t.Fatalf("Nudge 应钳到 -1570，got %v", got)
	}
}