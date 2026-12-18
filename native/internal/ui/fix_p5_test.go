package ui

import (
	"math"
	"runtime"
	"testing"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
	"rbeditor/internal/win32"
)

func newFixTestApp(t *testing.T) *App {
	t.Helper()
	runtime.LockOSThread()
	win32.EnablePerMonitorV2DPIAwareness()
	w, err := win32.NewWindow(win32.Config{Title: "rbfix", Width: 1440, Height: 900, MinWidth: 1000, MinHeight: 640})
	if err != nil {
		t.Fatalf("NewWindow: %v", err)
	}
	r, err := render.New(w.Handle())
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	r.Resize(w.ClientSize())
	t.Cleanup(func() {
		r.Close()
		w.Destroy()
	})
	return New(r)
}

func clickAt(a *App, x, y float32) {
	a.MouseMove(x, y)
	a.MouseDown(x, y, 0, 0)
	a.MouseUp(x, y, 0, 0)
}

func TestMenuBarClickAndDropdown(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	g := a.menuBarGeom(c)
	if len(g.buttons) != 2 || len(g.panels) != 2 {
		t.Fatalf("menu geometry: %+v", g)
	}
	// 文件按钮可点开/再点关闭
	fb := g.buttons[0].rect
	clickAt(a, (fb.L+fb.R)/2, (fb.T+fb.B)/2)
	if a.menuOpen != 0 {
		t.Fatalf("文件菜单未展开: %d", a.menuOpen)
	}
	// 悬停第二个菜单项
	it := g.panels[0].items[1]
	a.MouseMove((it.L+it.R)/2, (it.T+it.B)/2)
	if a.menuHoverItm != 1 {
		t.Fatalf("菜单项悬停未命中: %d", a.menuHoverItm)
	}
	// 点击面板内边距不关闭、不穿透
	pr := g.panels[0].rect
	a.MouseDown(pr.L+2, pr.B-2, 0, 0)
	if a.menuOpen != 0 {
		t.Fatalf("点击面板内边距不应关闭菜单")
	}
	// 此时文件菜单仍展开；点击工具栏量化 1/2 按钮：菜单关闭 + 按钮同次生效
	secW := tbW - c.bw - 24
	bx0 := float32(12) + c.bw + 10
	bw0 := secW - 2*c.bw - 20
	d0 := a.tbDims(c)
	qY := menuBarH + tbTopPad + d0.padTop + d0.titleH + 8 + 3 + c.bw + d0.rowQ/2
	qX := bx0 + 3 + c.bw + (bw0-6-2*c.bw-5*3)/6/2
	clickAt(a, qX, qY)
	if a.menuOpen != -1 {
		t.Fatalf("点击外部未关闭菜单: %d", a.menuOpen)
	}
	if a.State.Quant != 2 {
		t.Fatalf("菜单打开时点击工具栏未同次生效: quant=%d", a.State.Quant)
	}
	a.State.Quant = 16
	// 编辑菜单 + Esc 关闭
	eb := g.buttons[1].rect
	clickAt(a, (eb.L+eb.R)/2, (eb.T+eb.B)/2)
	if a.menuOpen != 1 {
		t.Fatalf("编辑菜单未展开: %d", a.menuOpen)
	}
	a.KeyDown(win32.VK_ESCAPE, 0)
	if a.menuOpen != -1 {
		t.Fatalf("Esc 未关闭菜单")
	}
	// 编辑菜单 -> 撤销 菜单项真正执行撤销
	a.State.Notes = nil
	a.touch("test", true) // 记录空快照
	a.State.Notes = []chart.MNote{{ID: "n1", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindNote}}
	clickAt(a, (eb.L+eb.R)/2, (eb.T+eb.B)/2)
	undoIt := g.panels[1].items[2]
	clickAt(a, (undoIt.L+undoIt.R)/2, (undoIt.T+undoIt.B)/2)
	if a.menuOpen != -1 {
		t.Fatalf("点击菜单项后未关闭")
	}
	if len(a.State.Notes) != 0 {
		t.Fatalf("编辑→撤销 未真正撤销: notes=%d", len(a.State.Notes))
	}
	// 重做菜单项应恢复音符
	ge := a.menuBarGeom(newCanvas(a, a.r))
	clickAt(a, (ge.buttons[1].rect.L+ge.buttons[1].rect.R)/2, (ge.buttons[1].rect.T+ge.buttons[1].rect.B)/2)
	redoIt := ge.panels[1].items[3]
	clickAt(a, (redoIt.L+redoIt.R)/2, (redoIt.T+redoIt.B)/2)
	if len(a.State.Notes) != 1 || a.State.Notes[0].ID != "n1" {
		t.Fatalf("编辑→重做 未恢复音符: %+v", a.State.Notes)
	}
	a.State.Notes = nil
	a.history = nil
	// 难度页签：切换并分别保存
	for i, d := range []chart.Difficulty{chart.Difficulty("Basic"), chart.Difficulty("Medium"), chart.Difficulty("Hard")} {
		if g.tabLabels[i] != string(d) {
			t.Fatalf("页签标签: %v", g.tabLabels)
		}
	}
	hardNote := chart.MNote{ID: "hard1", Side: chart.SideRed, Lane: 1, Time: 500, Kind: chart.KindNote}
	a.State.Notes = []chart.MNote{hardNote}
	clickAt(a, (g.tabs[0].L+g.tabs[0].R)/2, (g.tabs[0].T+g.tabs[0].B)/2)
	if a.State.Difficulty != chart.Difficulty("Basic") || len(a.State.Notes) != 0 {
		t.Fatalf("切到 Basic 失败: diff=%v notes=%d", a.State.Difficulty, len(a.State.Notes))
	}
	if len(a.State.BPMEvents) != 1 || a.State.BPMEvents[0].Bpm != 150 {
		t.Fatalf("新难度默认 BPM 不对: %+v", a.State.BPMEvents)
	}
	// 先切到 Medium 并写入音符（Basic 未访问过保持默认空谱面）
	gmed := a.menuBarGeom(newCanvas(a, a.r))
	clickAt(a, (gmed.tabs[1].L+gmed.tabs[1].R)/2, (gmed.tabs[1].T+gmed.tabs[1].B)/2)
	if a.State.Difficulty != chart.Difficulty("Medium") || len(a.State.Notes) != 0 {
		t.Fatalf("切到 Medium 应为空谱面: diff=%v notes=%d", a.State.Difficulty, len(a.State.Notes))
	}
	medNote := chart.MNote{ID: "med1", Side: chart.SideBlue, Lane: 2, Time: 700, Kind: chart.KindNote}
	a.State.Notes = []chart.MNote{medNote}
	// 点击 Hard 页签应恢复 Hard 音符
	gh := a.menuBarGeom(newCanvas(a, a.r))
	clickAt(a, (gh.tabs[2].L+gh.tabs[2].R)/2, (gh.tabs[2].T+gh.tabs[2].B)/2)
	if a.State.Difficulty != chart.Difficulty("Hard") || len(a.State.Notes) != 1 || a.State.Notes[0].ID != "hard1" {
		t.Fatalf("切回 Hard 未恢复谱面: diff=%v notes=%+v", a.State.Difficulty, a.State.Notes)
	}
	// 点击 Medium 页签应恢复 Medium 音符
	gm := a.menuBarGeom(newCanvas(a, a.r))
	clickAt(a, (gm.tabs[1].L+gm.tabs[1].R)/2, (gm.tabs[1].T+gm.tabs[1].B)/2)
	if a.State.Difficulty != chart.Difficulty("Medium") || len(a.State.Notes) != 1 || a.State.Notes[0].ID != "med1" {
		t.Fatalf("切回 Medium 未恢复谱面: diff=%v notes=%+v", a.State.Difficulty, a.State.Notes)
	}
}

func TestToolbarUniformVerticalRhythm(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	d := a.tbDims(c)
	want5 := d.padTop + d.titleH + 8 + (3*tbCheckH + 2*tbRowGap) + d.padTop
	want6 := d.padTop + d.titleH + 8 + (2*tbVolRow + tbRowGap) + d.padTop
	if math.Abs(float64(d.h5-want5)) > 1e-4 || math.Abs(float64(d.h6-want6)) > 1e-4 {
		t.Fatalf("h5/h6 与统一行距不一致: h5=%v want=%v h6=%v want=%v", d.h5, want5, d.h6, want6)
	}
	if tbRowStepChk != tbCheckH+tbRowGap {
		t.Fatalf("显示行距不等于 15+8: %v", tbRowStepChk)
	}
	if tbRowStepVol != tbVolRow+tbRowGap {
		t.Fatalf("音量行距不等于 20+8: %v", tbRowStepVol)
	}
	// 卡片间距统一为 8，并且默认 1440×900 窗口下不需要滚动条
	m := a.tbLayout(c)
	if m.maxScroll != 0 {
		t.Fatalf("默认窗口出现工具栏滚动: maxScroll=%v", m.maxScroll)
	}
	// 点击三个显示复选框，命中位置必须随新行距一致（互不重叠、各自生效）
	// 用 175% 缩放的 2498×1521 物理窗口不方便，这里用当前 r.Size 重新推算。
	cw, ch := a.r.Size()
	_ = cw
	_ = ch
	// 直接按 tbLayout 和 dims 推出显示复选框 y，逐一点击验证独立开关。
	secX := float32(12)
	secW := m.w - c.bw - 24
	if m.hasScroll {
		secW -= 8
	}
	bx := secX + c.bw + 10
	y := menuBarH + tbTopPad
	y += d.h1 + tbCardGap
	y += d.h2 + tbCardGap
	y += d.h3 + tbCardGap
	y += d.h4 + tbCardGap
	by := y + d.padTop + d.titleH + 8
	_ = bx
	beforeGrid, beforeRand, beforeSplit := a.State.ShowGrid, a.State.ShowRandom, a.State.SplitTop
	a.MouseDown(bx+20, by+7, 0, 0)
	a.MouseUp(bx+20, by+7, 0, 0)
	if a.State.ShowGrid == beforeGrid {
		t.Fatalf("显示第1行点击未命中")
	}
	a.MouseDown(bx+20, by+tbRowStepChk+7, 0, 0)
	a.MouseUp(bx+20, by+tbRowStepChk+7, 0, 0)
	if a.State.ShowRandom == beforeRand {
		t.Fatalf("显示第2行点击未命中")
	}
	a.MouseDown(bx+20, by+2*tbRowStepChk+7, 0, 0)
	a.MouseUp(bx+20, by+2*tbRowStepChk+7, 0, 0)
	if a.State.SplitTop == beforeSplit {
		t.Fatalf("显示第3行点击未命中")
	}
	// 点击两行之间的 8px 空隙不应触发任何一行
	a.State.ShowGrid, a.State.ShowRandom, a.State.SplitTop = true, true, true
	gapY := by + tbCheckH + 3
	a.MouseDown(bx+20, gapY, 0, 0)
	a.MouseUp(bx+20, gapY, 0, 0)
	if !a.State.ShowGrid || !a.State.ShowRandom || !a.State.SplitTop {
		t.Fatalf("复选框行间空隙不应触发切换")
	}
}

func TestExpandedWaveformReady(t *testing.T) {
	a := newFixTestApp(t)
	// 无波形时不应 panic 且 visibleWave 返回 false
	g := a.geom()
	if _, ok := a.visibleWave(g); ok {
		t.Fatalf("无波形时 visibleWave 应为 false")
	}
	// 构造 4 秒、每 10ms 一桶的方波包络（前 1s 静音，其余幅度 0.8）
	buckets := 400
	data := make([]float64, buckets*2)
	for i := 100; i < buckets; i++ {
		data[2*i] = -0.8
		data[2*i+1] = 0.8
	}
	a.State.Duration = 4
	a.State.Waveform = &Waveform{Duration: 4, Data: data}
	sp, ok := a.visibleWave(g)
	if !ok {
		t.Fatalf("有波形时 visibleWave 应可见")
	}
	if sp.buckets != buckets || sp.visTop <= sp.visBot {
		t.Fatalf("waveSpan 异常: %+v", sp)
	}
	// 带频谱：颜色取对应帧 RGB，alpha=0.5
	frames := 40
	cols := make([]int, frames*3)
	for i := 0; i < frames; i++ {
		cols[i*3] = 255
		cols[i*3+1] = (i * 5) & 0xFF
		cols[i*3+2] = 16
	}
	a.State.Spectrum = &BandAnalysis{Duration: 4, Frames: frames, HopSeconds: 0.1, Color: cols}
	col := a.bucketColor(150, sp, a.State.Waveform)
	if math.Abs(float64(col.A-0.5)) > 1e-6 || col.R < 0.9 {
		t.Fatalf("频谱颜色异常: %+v", col)
	}
	// 实际渲染路径（D2D）不 panic
	a.Render()
}
