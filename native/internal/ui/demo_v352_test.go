package ui

import (
	"fmt"
	"testing"

	"rbeditor/internal/chart"
)

// v3.52：悠久（6 代）官方街机框体 overlay（gmframe_00..05 gmframe 场景）测试。

func TestDemoV352FrameTexSubstitution(t *testing.T) {
	layer := func(kind uint8, name string) demoRFFrameLayer {
		return demoRFFrameLayer{kind: kind, name: name}
	}
	// timer_eff：60fps，每张贴图停 2 帧，112 帧循环（timer_eff_00..55）
	for _, tc := range []struct {
		tick int
		want string
	}{{0, "timer_eff_00"}, {1, "timer_eff_00"}, {2, "timer_eff_01"}, {109, "timer_eff_54"}, {110, "timer_eff_55"}, {111, "timer_eff_55"}, {112, "timer_eff_00"}, {118, "timer_eff_03"}, {-5, "timer_eff_02"}} {
		if got := demoRFFrameTex(layer(demoRFFrameTimer, "timer_eff_00"), "Hard", "red", "blue", tc.tick); got != tc.want {
			t.Fatalf("timer tick %d → %s want %s", tc.tick, got, tc.want)
		}
	}
	// 难度徽章：b / m / h / wh
	for diff, want := range map[string]string{"Basic": "frame_dif_b", "Medium": "frame_dif_m", "Hard": "frame_dif_h", "Extra": "frame_dif_wh", "": "frame_dif_wh"} {
		if got := demoRFFrameTex(layer(demoRFFrameDiff, "frame_dif_b"), diff, "red", "blue", 0); got != want {
			t.Fatalf("diff %q → %s want %s", diff, got, want)
		}
	}
	// 红蓝侧替换
	if got := demoRFFrameTex(layer(demoRFFrameOrbYou, "orb_red"), "Hard", "blue", "red", 0); got != "orb_blue" {
		t.Fatalf("you orb=%s want orb_blue", got)
	}
	if got := demoRFFrameTex(layer(demoRFFrameOrbRival, "orb_red"), "Hard", "blue", "red", 0); got != "orb_red" {
		t.Fatalf("rival orb=%s want orb_red", got)
	}
	if got := demoRFFrameTex(layer(demoRFFramePlayerYou, "player_you_red"), "Hard", "red", "blue", 0); got != "player_you_red" {
		t.Fatalf("player you=%s", got)
	}
	if got := demoRFFrameTex(layer(demoRFFramePlayerRival, "player_rival_red"), "Hard", "red", "blue", 0); got != "player_rival_blue" {
		t.Fatalf("player rival=%s want player_rival_blue", got)
	}
	// 固定层：round 为官方替换后的 00
	if got := demoRFFrameTex(layer(demoRFFrameFixed, "frame_round_00"), "Hard", "red", "blue", 0); got != "frame_round_00" {
		t.Fatalf("round=%s", got)
	}
	// 图层表覆盖 10 个贴图层，包含 frame_up/frame_down/vs_text/frame_dif/frame_round/orb×2/player×2/timer
	kinds := map[uint8]int{}
	for _, q := range demoRFFrameLayers {
		kinds[q.kind]++
	}
	if len(demoRFFrameLayers) != 10 || kinds[demoRFFrameTimer] != 1 || kinds[demoRFFrameDiff] != 1 ||
		kinds[demoRFFrameOrbYou] != 1 || kinds[demoRFFrameOrbRival] != 1 ||
		kinds[demoRFFramePlayerYou] != 1 || kinds[demoRFFramePlayerRival] != 1 || kinds[demoRFFrameFixed] != 4 {
		t.Fatalf("图层表异常: len=%d kinds=%v", len(demoRFFrameLayers), kinds)
	}
	// 框体几何：798×1360，左右各比 768 场地宽 15；tick 换算 60fps
	if demoRFFrameW != 798 || demoRFFrameH != 1360 || demoRFFrameMarginX != 15 || demoRFFrameTimerFrames != 112 {
		t.Fatalf("框体常量异常")
	}
	if got := demoRFFrameTick(1000); got != 60 {
		t.Fatalf("tick(1000ms)=%d want 60", got)
	}
	if got := demoRFFrameTick(250); got != 15 {
		t.Fatalf("tick(250ms)=%d want 15", got)
	}
}

func TestDemoV352FrameAssets(t *testing.T) {
	need := []string{"frame_up", "frame_down", "vs_text", "frame_dif_b", "frame_dif_m", "frame_dif_h", "frame_dif_wh",
		"frame_round_00", "orb_red", "orb_blue", "player_you_red", "player_you_blue", "player_rival_red", "player_rival_blue"}
	for i := 0; i < 56; i++ {
		need = append(need, fmt.Sprintf("timer_eff_%02d", i))
	}
	a := newFixTestApp(t)
	if a.r == nil {
		t.Skip("无渲染器")
	}
	for _, name := range need {
		id := "rfui/gmframe00_" + name
		if !a.r.HasImage(id) {
			t.Fatalf("框体素材缺失: %s", id)
		}
	}
}

func TestDemoV352FrameDraw(t *testing.T) {
	a := newFixTestApp(t)
	a.State.BPMEvents = []chart.BpmEvent{{Time: 0, Bpm: 150}}
	a.State.Notes = []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 2, Time: 2000, Kind: chart.KindNote},
		{ID: "n2", Side: chart.SideRed, Lane: 4, Time: 3000, Kind: chart.KindNote},
	}
	d := a.buildDemo()
	a.demo = d
	if !d.isReflesia() {
		t.Fatalf("默认应为悠久皮肤")
	}
	// 框体原点：798 比 768 宽 15 逻辑像素、与场地 center 对齐
	L := a.demoLayoutNow()
	ox, oy, unit, ok := demoRFFrameOrigin(L.courtR)
	if !ok {
		t.Fatalf("悠久场地应有框体原点")
	}
	if want := float64(L.courtR.boxL) - 15*unit; ox != want {
		t.Fatalf("框体 ox=%v want %v", ox, want)
	}
	if oy != float64(L.courtR.boxT) {
		t.Fatalf("框体 oy=%v want %v", oy, L.courtR.boxT)
	}
	// 不同时间/难度/2P 渲染冒烟（frame 层按 tick 切 timer_eff、按难度切 dif 徽章）
	for _, now := range []float64{0, 250, 1833, 2000, 5000} {
		d.now = now
		a.Render()
	}
	d.diff = "Basic"
	d.now = 1000
	a.Render()
	d.diff = "Medium"
	a.Render()
	d.diff = "Hard"
	a.Render()

	// 经典皮肤不画框体
	a.setDemoSkin(demoSkinClassic)
	d.now = 1000
	a.Render()
	if _, _, _, ok := demoRFFrameOrigin(a.demoLayoutNow().courtR); ok {
		t.Fatalf("经典皮肤场地不应有 6 代框体原点")
	}
}
