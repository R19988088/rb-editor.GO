package ui

import (
	"strings"
	"testing"

	"rbeditor/internal/render"
)

func containsStr(s, sub string) bool { return strings.Contains(s, sub) }

func TestEditorHoverTips(t *testing.T) {
	a := newFixTestApp(t)
	a.Render()
	c := newCanvas(a, a.r)
	m := a.tbLayout(c)
	secW := m.w - c.bw - 24
	if m.hasScroll {
		secW -= 8
	}
	bx := float32(12) + c.bw + 10
	bw := secW - 2*c.bw - 20
	d := a.tbDims(c)
	ys := float32(menuBarH) + tbTopPad - a.tbScroll
	if d.hasMeter {
		ys += d.hMeter + tbCardGap
	}
	ys += d.h1 + tbCardGap // 跳过量化卡片
	by := ys + d.padTop + d.titleH + 8
	ix, iy := bx+3+c.bw, by+3+c.bw
	iw := bw - 6 - 2*c.bw
	colW := (iw - 3) / 2

	// 放置工具按钮：音符（第 0 行第 2 列）
	tx := ix + 1*(colW+3) + colW/2
	ty := iy + d.rowSeg/2
	a.MouseMove(tx, ty)
	if a.uiTip != toolTipText(ToolNote) {
		t.Fatalf("tool hover tip=%q want %q", a.uiTip, toolTipText(ToolNote))
	}

	// 顶部菜单栏：Github / 难度页签悬停提示
	gmb := a.menuBarGeom(c)
	a.MouseMove(gmb.github.L+gmb.github.w()/2, gmb.github.T+gmb.github.h()/2)
	if a.uiTip != "打开 GitHub 仓库" {
		t.Fatalf("github tip=%q", a.uiTip)
	}
	a.MouseMove(gmb.tabs[1].L+gmb.tabs[1].w()/2, gmb.tabs[1].T+gmb.tabs[1].h()/2)
	if a.uiTip == "" || !containsStr(a.uiTip, "难度等级（1–12）") {
		t.Fatalf("difficulty tab tip=%q", a.uiTip)
	}

	// 播放条：倍速 − 按钮 / 数值框 / ＋ 按钮 / 进度条
	_, tg, _ := a.transportRect()
	a.MouseMove(tg.rateDecX+tg.rateBtnW/2, tg.rateY+tg.rateBtnH/2)
	if a.uiTip != "降低播放倍速 0.1x" {
		t.Fatalf("rate dec tip=%q", a.uiTip)
	}
	a.MouseMove(tg.rateValX+tg.rateValW/2, tg.rateY+tg.rateBtnH/2)
	if a.uiTip != "播放倍速（0.1x–1.0x，每次 0.1）" {
		t.Fatalf("rate value tip=%q", a.uiTip)
	}
	a.MouseMove(tg.rateIncX+tg.rateBtnW/2, tg.rateY+tg.rateBtnH/2)
	if a.uiTip != "提高播放倍速 0.1x" {
		t.Fatalf("rate inc tip=%q", a.uiTip)
	}
	a.MouseMove(tg.seekX+tg.seekW/2, tg.seekY+8)
	if a.uiTip != "点击或拖动跳转进度" {
		t.Fatalf("seek tip=%q", a.uiTip)
	}

	// 移回谱面舞台内：通用提示清空
	g := a.geom()
	a.MouseMove(g.fieldL+100, g.fieldT+200)
	if a.uiTip != "" {
		t.Fatalf("uiTip should clear inside field, got %q", a.uiTip)
	}

	// 鼠标离开窗口：提示清空
	a.MouseMove(tg.rateDecX+tg.rateBtnW/2, tg.rateY+tg.rateBtnH/2)
	a.MouseLeave()
	if a.uiTip != "" {
		t.Fatalf("uiTip should clear on leave, got %q", a.uiTip)
	}

	// 长提示自动折行，每行不超过最大宽度
	st := c.textStyle(11, 400, render.Hex(0xcfe6ff))
	lines := a.wrapEditorTip(toolTipText(ToolSlide), st, 360)
	if len(lines) < 2 {
		t.Fatalf("long tip should wrap, got %d line(s)", len(lines))
	}
	for _, ln := range lines {
		if w := a.measure(ln, st); w > 360 {
			t.Fatalf("wrapped line too wide: %v %q", w, ln)
		}
	}
	// 绘制不崩溃
	a.uiTip = toolTipText(ToolSlide)
	a.uiTipX, a.uiTipY = 240, 300
	a.Render()
}
