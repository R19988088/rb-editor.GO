package ui

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
)

// 已加载/保存过的工程按 Ctrl+S 直接写回原 .rbproj，不再弹保存对话框。
func TestSaveLoadedProjectDirectly(t *testing.T) {
	a := New(nil)
	a.State.SongTitle = "Direct Save"
	a.State.Notes = []chart.MNote{{ID: "n1", Side: chart.SideRed, Time: 1234, Kind: chart.KindNote}}
	bytes, err := a.buildProjectBytes()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	path := filepath.Join(t.TempDir(), "direct.rbproj")
	if err := os.WriteFile(path, bytes, 0o644); err != nil {
		t.Fatal(err)
	}
	b := New(nil)
	if err := b.OpenPath(path); err != nil {
		t.Fatalf("OpenPath: %v", err)
	}
	if b.project.projPath != path {
		t.Fatalf("projPath=%q want %q", b.project.projPath, path)
	}
	b.State.Notes = append(b.State.Notes, chart.MNote{ID: "n2", Side: chart.SideBlue, Time: 2345, Kind: chart.KindNote})
	b.State.Dirty = true
	b.cmdSaveProject() // 直接写回，不走 SaveFileDialog
	if b.State.Dirty {
		t.Fatal("直接保存后 Dirty 应为 false")
	}
	c := New(nil)
	if err := c.OpenPath(path); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(c.State.Notes) != 2 {
		t.Fatalf("直接保存后重新打开应有 2 个音符，实际 %d", len(c.State.Notes))
	}
}

// 修改谱面 offset 时波形/音频位置不动、只移动谱面（黄线/音符）；真实引擎的播放头也保持同一音频位置。
func TestOffsetChangeKeepsAudioPositionWithEngine(t *testing.T) {
	a := newFixTestApp(t)
	eng := audio.NewEngine()
	defer eng.Close()
	a.State.MusicVol = 0
	a.State.HitVol = 0
	a.pushSettingsToEngine()
	a.AttachEngine(eng)
	dec := &audio.DecodedAudio{
		SampleRate: 48000,
		Frames:     48000 * 20,
		Channels:   [][]float32{make([]float32, 48000*20)},
	}
	eng.SetAudio(audio.PrepareDecoded(dec))
	a.State.HasAudio = true
	a.State.AudioMS = 20000
	a.State.Lead = 1500
	a.State.Delay = 0
	a.refreshDuration()
	a.seekTo(1000) // 音频位置 = 1000+1500 = 2500
	if math.Abs(a.State.Now-1000) > 1e-6 {
		t.Fatalf("seekTo=%v want 1000", a.State.Now)
	}
	a.setChartOffset(978) // Δ=-522 → Now=1522，音频位置仍 2500
	if math.Abs(a.State.Now-1522) > 1e-6 {
		t.Fatalf("改 offset 后 Now=%v want 1522", a.State.Now)
	}
	if got := eng.NowMS(); math.Abs(got-1522) > 1e-6 {
		t.Fatalf("引擎位置未同步: %v want 1522", got)
	}
	if math.Abs(a.State.Now+a.State.Lead-2500) > 1e-6 {
		t.Fatalf("有效音频位置变了: %v want 2500", a.State.Now+a.State.Lead)
	}
}

// 修改「偏移补偿」也同样不移动音频显示，只移动谱面（有效 offset = 谱面 offset + 偏移补偿）。
func TestDelayChangeKeepsAudioPosition(t *testing.T) {
	a := newFixTestApp(t)
	a.State.HasAudio = true
	a.State.AudioMS = 20000
	a.State.Lead = 1500
	a.State.Delay = 70
	a.refreshDuration()
	a.State.Now = 1000
	before := a.State.Now + a.State.Lead + a.State.Delay
	a.changeDelay(120)
	if a.State.Delay != 120 {
		t.Fatalf("Delay=%v want 120", a.State.Delay)
	}
	if got := a.State.Now + a.State.Lead + a.State.Delay; math.Abs(got-before) > 1e-6 {
		t.Fatalf("改偏移补偿后音频位置变了: %v want %v", got, before)
	}
	if math.Abs(a.State.Now-950) > 1e-6 {
		t.Fatalf("Now=%v want 950", a.State.Now)
	}
}

// 有音频时允许滚轮/跳转到 offset（音频 0）之前，但不能越过音频 0。
func TestScrollIntoPreOffsetAudio(t *testing.T) {
	a := newFixTestApp(t)
	a.State.HasAudio = true
	a.State.AudioMS = 20000
	a.State.Lead = 1500
	a.State.Delay = 70
	a.refreshDuration()
	a.State.Now = 0
	a.scrollBy(99999) // 向下滚很多：应该停在 minNowMS=-1570 而不是卡在 0
	if math.Abs(a.State.Now-(-1570)) > 1e-6 {
		t.Fatalf("scrollBy 下限=%v want -1570", a.State.Now)
	}
	a.scrollBy(-100)
	if a.State.Now <= -1570 {
		t.Fatalf("应能从 offset 前继续向上滚回来，got %v", a.State.Now)
	}
	a.seekTo(-99999)
	if math.Abs(a.State.Now-(-1570)) > 1e-6 {
		t.Fatalf("seekTo 下限=%v want -1570", a.State.Now)
	}
	a.seekTo(-500)
	if math.Abs(a.State.Now-(-500)) > 1e-6 {
		t.Fatalf("seekTo 应允许 offset 前位置，got %v", a.State.Now)
	}
	// 无音频仍不允许负时间
	b := newFixTestApp(t)
	b.State.Duration = 10000
	b.State.Now = 0
	b.scrollBy(99999)
	if b.State.Now != 0 {
		t.Fatalf("无音频不应滚到负时间: %v", b.State.Now)
	}
}

// 停在 offset 前（负谱面时间）时，Tick 不能用引擎时钟把 State.Now 夹回 0；点播放必须从停住的位置开始，
// 并忽略引擎内部独立记录的旧进度。
func TestTickAndPlayKeepStoppedPreOffsetPosition(t *testing.T) {
	a := newFixTestApp(t)
	eng := audio.NewEngine()
	defer eng.Close()
	a.State.MusicVol = 0
	a.State.HitVol = 0
	a.pushSettingsToEngine()
	a.AttachEngine(eng)
	dec := &audio.DecodedAudio{
		SampleRate: 48000,
		Frames:     48000 * 20,
		Channels:   [][]float32{make([]float32, 48000*20)},
	}
	eng.SetAudio(audio.PrepareDecoded(dec))
	a.State.HasAudio = true
	a.State.AudioMS = 20000
	a.State.Lead = 1500
	a.State.Delay = 70
	a.refreshDuration()
	a.seekTo(0)
	a.setChartOffset(3070) // Δ=+1570：音频不动，Now 变为 -1570（offset 前）
	if math.Abs(a.State.Now-(-1570)) > 1e-6 {
		t.Fatalf("after offset Now=%v want -1570", a.State.Now)
	}
	a.Tick()
	if math.Abs(a.State.Now-(-1570)) > 20 {
		t.Fatalf("Tick 把 offset 前的位置夹走了: %v want -1570", a.State.Now)
	}
	// 模拟界面停在 -1200，而引擎内部还留着别的进度（独立记录）——点播放应从 -1200 开始。
	a.State.Now = -1200
	a.State.Playing = false
	eng.Seek(9000)
	a.togglePlay()
	if math.Abs(a.State.Now-(-1200)) > 150 {
		t.Fatalf("点击播放后位置=%v want -1200（不能回到起始线）", a.State.Now)
	}
	if got := eng.NowMS(); math.Abs(got-(-1200)) > 150 {
		t.Fatalf("引擎从独立进度起播: %v want -1200", got)
	}
	if a.State.Playing {
		a.togglePlay() // 暂停，便于 Close
	}
}

// 调节 offset 后进入游戏演示（经典/悠久皮肤一致）：演示从音频 0 对应的谱面时间起播，不裁掉开头音频。
func TestDemoPreRollsAudioStartForBothSkins(t *testing.T) {
	for _, sk := range []demoSkin{demoSkinClassic, demoSkinReflesia} {
		a := newFixTestApp(t)
		a.editorSkin = sk
		a.State.HasAudio = true
		a.State.AudioMS = 60000
		a.State.Lead = 3000
		a.State.Delay = 70
		a.refreshDuration()
		a.State.FlyTime = 2400
		a.State.Notes = []chart.MNote{{ID: "n1", Side: chart.SideRed, Lane: 0, Time: 4000, Kind: chart.KindNote}}
		d := a.buildDemo()
		want := -float64(3000 + 70)
		if math.Abs(d.startMS-want) > 1e-6 {
			t.Fatalf("skin=%v demo startMS=%v want %v（音频 0 对应谱面时间）", sk, d.startMS, want)
		}
		if d.endMS <= d.startMS {
			t.Fatalf("skin=%v endMS=%v startMS=%v", sk, d.endMS, d.startMS)
		}
	}
}