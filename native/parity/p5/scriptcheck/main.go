package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
	"rbeditor/internal/ui"
	"rbeditor/internal/win32"
)

// P5 脚本化交互自测：在真实 D2D 窗口上按坐标驱动 App 的输入事件并断言状态。
// 运行：go run ./parity/p5/scriptcheck

type env struct {
	w, h       float32
	scale, bw  float32
	fieldL     float32
	fieldT     float32
	fieldB     float32
	fieldW     float32
	hState     float32
	judgeRel   float32 // judgeY 相对 field 顶
	bodyHState float32
	px         float64
	r          *render.Renderer
}

var failures []string

func check(name string, ok bool, detail string) {
	if ok {
		fmt.Printf("PASS  %s\n", name)
	} else {
		fmt.Printf("FAIL  %s  %s\n", name, detail)
		failures = append(failures, name+": "+detail)
	}
}

func approx(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func newEnv() *env {
	runtime.LockOSThread()
	win32.EnablePerMonitorV2DPIAwareness()
	w, err := win32.NewWindow(win32.Config{Title: "rbscript", Width: 1440, Height: 900, MinWidth: 1000, MinHeight: 640})
	if err != nil {
		panic(err)
	}
	r, err := render.New(w.Handle())
	if err != nil {
		panic(err)
	}
	cw, ch := w.ClientSize()
	r.Resize(cw, ch)
	sc := r.Scale()
	if sc <= 0 {
		sc = 1
	}
	px := math.Floor(float64(sc))
	bw := float32(px / float64(sc))
	add := func(x, y float64) float32 { return float32(math.Floor(x*float64(sc))/float64(sc) + y) }
	e := &env{r: r, scale: sc, bw: bw}
	e.w, e.h = r.Size()
	e.fieldL = add(250, 0) + (e.w-250-1124)/2
	e.fieldT = add(46, 0)
	e.fieldW = 1124
	stageH := e.h - 46
	legendH := float32(30)
	transportH := 16 + 30 + bw
	fieldH := stageH - legendH - transportH
	e.fieldB = e.fieldT + fieldH
	e.hState = float32(math.Round(float64(fieldH)))
	e.bodyHState = e.hState - 48
	e.judgeRel = e.hState - 62
	chart.SetZoom(1)
	e.px = chart.PxPerMs()
	return e
}

func newApp() *ui.App {
	a := ui.New(nil)
	// 使用全局 renderer 需借由 ui.New(e.r)；这里由调用方覆盖
	return a
}

func (e *env) app() *ui.App { return ui.New(e.r) }

// 音符中心在客户区坐标（field 本地 y 与 judgeRel 对应）。
func (e *env) noteXY(a *ui.App, side chart.Side, lane int, top bool, t float64) (float32, float32) {
	var lx float64
	if top {
		lx = chart.TopLaneX(side, lane, chart.LayoutClassic)
	} else {
		lx = chart.MainLaneX(side, lane, chart.LayoutClassic)
	}
	y := e.judgeRel - float32((t-a.State.Now)*e.px)
	return e.fieldL + float32(lx), e.fieldT + y
}

// 画布坐标→客户坐标（用于空白处点击/框选）。
func (e *env) fieldXY(a *ui.App, lx, lyField float32) (float32, float32) {
	return e.fieldL + lx, e.fieldT + lyField
}

func (e *env) timeY(a *ui.App, t float64) float32 {
	return e.judgeRel - float32((t-a.State.Now)*e.px)
}

func click(a *ui.App, x, y float32) {
	a.MouseMove(x, y)
	a.MouseDown(x, y, 0, 0)
	a.MouseUp(x, y, 0, 0)
}

func rclick(a *ui.App, x, y float32) {
	a.MouseMove(x, y)
	a.MouseDown(x, y, 1, 0)
	a.MouseUp(x, y, 1, 0)
}

func drag(a *ui.App, x1, y1, x2, y2 float32, mods uint32) {
	a.MouseMove(x1, y1)
	a.MouseDown(x1, y1, 0, mods)
	n := 6
	for i := 1; i <= n; i++ {
		t := float32(i) / float32(n)
		a.MouseMove(x1+(x2-x1)*t, y1+(y2-y1)*t)
	}
	a.MouseUp(x2, y2, 0, mods)
}

func key(a *ui.App, vk uint32, mods uint32) { a.KeyDown(vk, mods) }

func (e *env) metaClick(a *ui.App, col, row int) {
	// 量化区：6 列 2 行
	lhQ := e.lh("1/16", 9.5, 400)
	padTop := e.bw + 10
	titleH := e.lh("量化", 9.5, 700)
	rowQ := 10 + lhQ
	quantH := 6 + 2*e.bw + 2*rowQ + 3
	h1 := padTop + titleH + 8 + quantH + padTop
	_ = h1
	secX := float32(12)
	secW := 250 - e.bw - 24
	bx := secX + e.bw + 10
	bw := secW - 2*e.bw - 20
	by := 58 + padTop + titleH + 8
	ix, iy := bx+3+e.bw, by+3+e.bw
	iw := bw - 6 - 2*e.bw
	gap := float32(3)
	colW := (iw - 5*gap) / 6
	rx := ix + float32(col)* (colW+gap)
	ry := iy + float32(row)*(rowQ+gap)
	click(a, rx+colW/2, ry+rowQ/2)
}

func (e *env) lh(s string, size float32, weight int) float32 {
	_, h := e.r.Measure(s, render.TextStyle{Family: "Inter", Size: size, Weight: 400})
	return float32(math.Round(float64(h*e.scale))) / e.scale
}

func (e *env) toolClick(a *ui.App, idx int) {
	padTop := e.bw + 10
	titleH := e.lh("量化", 9.5, 700)
	lhQ := e.lh("1/16", 9.5, 400)
	rowQ := 10 + lhQ
	quantH := 6 + 2*e.bw + 2*rowQ + 3
	h1 := padTop + titleH + 8 + quantH + padTop
	ys := float32(58) + h1 + 8
	secX := float32(12)
	secW := 250 - e.bw - 24
	bx := secX + e.bw + 10
	bw := secW - 2*e.bw - 20
	by := ys + padTop + titleH + 8
	ix, iy := bx+3+e.bw, by+3+e.bw
	iw := bw - 6 - 2*e.bw
	gap := float32(3)
	colW := (iw - gap) / 2
	rowSeg := float32(27)
	rx := ix + float32(idx%2)*(colW+gap)
	ry := iy + float32(idx/2)*(rowSeg+gap)
	click(a, rx+colW/2, ry+rowSeg/2)
}

func main() {
	e := newEnv()
	defer e.r.Close()
	if len(os.Args) > 1 && os.Args[1] == "--geom" {
		fmt.Printf("w=%.4f h=%.4f scale=%.4f bw=%.6f fieldL=%.4f fieldT=%.4f hState=%.4f judgeRel=%.4f bodyHState=%.4f px=%.8f\n",
			e.w, e.h, e.scale, e.bw, e.fieldL, e.fieldT, e.hState, e.judgeRel, e.bodyHState, e.px)
		return
	}

	// 1. 音符放置 / 长按拖拽
	{
		a := e.app()
		x, y := e.noteXY(a, chart.SideRed, 0, false, 1000)
		click(a, x, y)
		check("note 工具单击新建音符", len(a.State.Notes) == 1 && a.State.Notes[0].Kind == chart.KindNote, fmt.Sprintf("%+v", a.State.Notes))
		expT := chart.SnapTime(a.State.BPMEvents, 1000, 16)
		check("新建音符吸附量化", len(a.State.Notes) == 1 && approx(a.State.Notes[0].Time, expT, 0.01), fmt.Sprintf("got %v want %v", a.State.Notes[0].Time, expT))
		if len(a.State.Notes) == 1 {
			n := a.State.Notes[0]
			check("新建音符 vo/random/fly 默认", !n.IsVo() && !n.IsRandom() && n.Fly != nil && approx(*n.Fly, 2000, 0.01), fmt.Sprintf("vo=%v rnd=%v fly=%v", n.IsVo(), n.IsRandom(), n.Fly))
			// 在另一条轨道上按下并向上拖出长按
			lx, ly := e.noteXY(a, chart.SideRed, 1, false, 1200)
			lx2, ly2 := e.noteXY(a, chart.SideRed, 1, false, 1600)
			drag(a, lx, ly, lx2, ly2, 0)
			check("长按拖拽生成 long", len(a.State.Notes) == 2 && a.State.Notes[1].Kind == chart.KindLong, fmt.Sprintf("n=%d notes=%+v", len(a.State.Notes), a.State.Notes))
			if len(a.State.Notes) == 2 {
				n = a.State.Notes[1]
				startT := chart.SnapTime(a.State.BPMEvents, 1200, 16)
				expEnd := chart.SnapTime(a.State.BPMEvents, 1600, 16)
				expLen := math.Round(math.Abs(expEnd - startT))
				check("长按时长/起点正确", n.LongTime != nil && approx(*n.LongTime, expLen, 0.01) && approx(n.Time, startT, 0.01), fmt.Sprintf("len=%v time=%v expLen=%v", n.LongTime, n.Time, expLen))
			}
		}
	}

	// 2. 选择 / 框选 / Shift 追加 / Esc
	{
		a := e.app()
		e.clickNote(a, chart.SideRed, 0, false, 1000)
		e.clickNote(a, chart.SideRed, 2, false, 1400)
		x1, y1 := e.noteXY(a, chart.SideRed, 0, false, 1000)
		x2, y2 := e.noteXY(a, chart.SideRed, 2, false, 1400)
		a.State.Tool = ui.ToolSelect
		a.MouseDown(x2, y2, 0, 0)
		a.MouseUp(x2, y2, 0, 0)
		check("单击选中音符", len(a.State.Selected) == 1, fmt.Sprintf("%v", a.State.Selected))
		id1 := a.State.Selected[0]
		a.MouseDown(x1, y1, 0, win32.MK_SHIFT)
		a.MouseUp(x1, y1, 0, win32.MK_SHIFT)
		check("Shift 追加选择", len(a.State.Selected) == 2, fmt.Sprintf("%v", a.State.Selected))
		a.MouseDown(x1, y1, 0, win32.MK_SHIFT)
		a.MouseUp(x1, y1, 0, win32.MK_SHIFT)
		check("Shift 再点取消追加", len(a.State.Selected) == 1 && a.State.Selected[0] == id1, fmt.Sprintf("%v", a.State.Selected))
		// 框选（覆盖 1P 整侧）
		top := e.fieldT + e.timeY(a, 1600)
		bot := e.fieldT + e.timeY(a, 800)
		xl := e.fieldL + float32(chart.SideX(chart.SideRed)) + 20
		xr := e.fieldL + float32(chart.SideX(chart.SideRed)) + float32(chart.SIDEW) - 20
		drag(a, xl, top, xr, bot, 0)
		check("框选覆盖两颗音符", len(a.State.Selected) == 2, fmt.Sprintf("selected=%v", a.State.Selected))
		key(a, 0x1B, 0)
		check("Esc 清空选择", len(a.State.Selected) == 0, fmt.Sprintf("%v", a.State.Selected))
	}

	// 3. 剪贴板 + 撤销/重做
	{
		a := e.app()
		x, y := e.noteXY(a, chart.SideRed, 1, false, 1000)
		click(a, x, y)
		a.State.Tool = ui.ToolSelect
		key(a, 'A', win32.MK_CONTROL)
		check("Ctrl+A 全选", len(a.State.Selected) == 1, fmt.Sprintf("%v", a.State.Selected))
		key(a, 'C', win32.MK_CONTROL)
		key(a, 'V', win32.MK_CONTROL) // now=0 → 原地粘贴
		check("Ctrl+V 粘贴音符", len(a.State.Notes) == 2 && len(a.State.Selected) == 1, fmt.Sprintf("n=%d sel=%v", len(a.State.Notes), a.State.Selected))
		if len(a.State.Notes) == 2 {
			check("粘贴后选中新音符", a.State.Selected[0] == a.State.Notes[1].ID, "")
		}
		key(a, 'Z', win32.MK_CONTROL)
		check("Ctrl+Z 撤销粘贴", len(a.State.Notes) == 1, fmt.Sprintf("n=%d", len(a.State.Notes)))
		key(a, 'Z', win32.MK_CONTROL|win32.MK_SHIFT)
		check("Ctrl+Shift+Z 重做粘贴", len(a.State.Notes) == 2, fmt.Sprintf("n=%d", len(a.State.Notes)))
		// 移动到播放头 2000 再粘贴
		a.State.Now = 2000
		key(a, 'V', win32.MK_CONTROL)
		check("Ctrl+V 粘贴到播放头", len(a.State.Notes) == 3 && approx(a.State.Notes[2].Time, 2000, 0.01), fmt.Sprintf("n=%d t=%v", len(a.State.Notes), a.State.Notes[len(a.State.Notes)-1].Time))
		// Delete 删除选中
		key(a, 0x2E, 0)
		check("Delete 删除选中", len(a.State.Notes) == 2, fmt.Sprintf("n=%d", len(a.State.Notes)))
		key(a, 'Z', win32.MK_CONTROL)
		check("撤销删除", len(a.State.Notes) == 3, fmt.Sprintf("n=%d", len(a.State.Notes)))
	}

	// 4. Chain 框选（同轨两颗）
	{
		a := e.app()
		e.clickNote(a, chart.SideRed, 0, false, 1000)
		e.clickNote(a, chart.SideRed, 0, false, 1400)
		a.State.Tool = ui.ToolChain
		lx := float32(chart.MainLaneX(chart.SideRed, 0, chart.LayoutClassic))
		top := e.fieldT + e.timeY(a, 1600)
		bot := e.fieldT + e.timeY(a, 800)
		drag(a, e.fieldL+lx-20, top, e.fieldL+lx+20, bot, 0)
		check("Chain 框选创建链", len(a.State.Chains) == 1 && len(a.State.Chains[0]) == 2, fmt.Sprintf("chains=%v notes=%d tool=%s", a.State.Chains, len(a.State.Notes), a.State.Tool))
		if len(a.State.Chains) == 1 {
			rclick(a, e.fieldL+lx, e.fieldT+e.timeY(a, 1000))
			check("右键音符拆链", len(a.State.Chains) == 0 && len(a.State.Notes) == 2, fmt.Sprintf("chains=%v notes=%d", a.State.Chains, len(a.State.Notes)))
		}
	}

	// 5. BPM 工具：新增（提示框）/ 单击编辑取消 / 右键删除 / 拖动
	{
		a := e.app()
		a.State.Tool = ui.ToolBPM
		lx := float32(chart.MainLaneX(chart.SideRed, 0, chart.LayoutClassic)) + 80
		_, cy := e.fieldXY(a, lx, e.timeY(a, 1000))
		click(a, e.fieldL+lx, cy)
		// 输入 180 回车
		a.Char('1')
		a.Char('8')
		a.Char('2')
		key(a, 0x08, 0) // 退格
		a.Char('0')
		key(a, 0x0D, 0)
		expT := chart.SnapTime(a.State.BPMEvents, 1000, 16)
		found := false
		for _, ev := range a.State.BPMEvents {
			if approx(ev.Time, expT, 0.01) && approx(ev.Bpm, 180, 0.001) {
				found = true
			}
		}
		check("BPM 新增（提示框输入 180）", found && len(a.State.BPMEvents) == 2, fmt.Sprintf("%+v", a.State.BPMEvents))
		// 单击已有 BPM 线弹出编辑，Esc 取消
		before := len(a.State.BPMEvents)
		edX := float32(chart.MainLaneX(chart.SideRed, 0, chart.LayoutClassic)) + 80
		edY := e.fieldT + e.timeY(a, expT)
		click(a, e.fieldL+edX, edY)
		key(a, 0x1B, 0)
		check("BPM 单击编辑可取消", len(a.State.BPMEvents) == before, fmt.Sprintf("%+v", a.State.BPMEvents))
		// 右键删除刚加的 BPM
		rclick(a, e.fieldL+edX, edY)
		check("BPM 右键删除", len(a.State.BPMEvents) == 1, fmt.Sprintf("%+v", a.State.BPMEvents))
		// 拖动 time=0 的 BPM 线（向上移动 50px 即更晚）
		dx, dy := e.fieldL+lx, e.fieldT+e.timeY(a, 0)
		a.MouseMove(dx, dy)
		a.MouseDown(dx, dy, 0, 0)
		a.MouseMove(dx, dy-50)
		a.MouseUp(dx, dy-50, 0, 0)
		ev := a.State.BPMEvents[0]
		expMove := math.Round(50 / e.px)
		check("BPM 拖动改时间", len(a.State.BPMEvents) == 1 && approx(ev.Time, expMove, 1), fmt.Sprintf("t=%v want≈%v", ev.Time, expMove))
	}

	// 6. Slide 工具：创建折线 / 拐点删除 / 随机音符转 slide / 右键取消新建
	{
		a := e.app()
		// 先放一颗随机音符（note 工具 + patchPlace 随机）
		a.State.Tool = ui.ToolNote
		a.State.Place.Random = true
		x0, y0 := e.noteXY(a, chart.SideRed, 0, false, 1000)
		click(a, x0, y0)
		id := a.State.Notes[0].ID
		a.State.Tool = ui.ToolSlide
		// 点已有随机音符作 head → 清除 random
		click(a, x0, y0)
		check("Slide 点已有随机音符清除 random", len(a.State.Notes) == 1 && !a.State.Notes[0].IsRandom(), fmt.Sprintf("random=%v", a.State.Notes[0].IsRandom()))
		x1, y1 := e.noteXY(a, chart.SideRed, 2, false, 1400)
		click(a, x1, y1)
		x2, y2 := e.noteXY(a, chart.SideRed, 0, false, 1800)
		click(a, x2, y2)
		n := a.State.Notes[0]
		check("Slide 连续点击生成 3 节点", n.Kind == chart.KindSlide && len(chart.SlideNodes(&n)) == 3 && n.ID == id, fmt.Sprintf("kind=%s path=%v", n.Kind, n.SlidePath))
		// 右键拐点：第一次右键先取消当前 slide 链头，再右键删除拐点 index1
		rclick(a, x1, y1)
		check("Slide 右键先取消当前链头", len(chart.SlideNodes(&a.State.Notes[0])) == 3, fmt.Sprintf("path=%v", a.State.Notes[0].SlidePath))
		rclick(a, x1, y1)
		n = a.State.Notes[0]
		check("Slide 右键删除拐点", n.Kind == chart.KindSlide && len(chart.SlideNodes(&n)) == 2, fmt.Sprintf("path=%v", n.SlidePath))
		// 新开始并右键取消 → 只留单音符被删
		cx, cy := e.noteXY(a, chart.SideBlue, 0, false, 900)
		click(a, cx, cy)
		before := len(a.State.Notes)
		rclick(a, cx, cy)
		check("Slide 单节点右键取消并删除", len(a.State.Notes) == before-1, fmt.Sprintf("before=%d after=%d", before, len(a.State.Notes)))
	}

	// 7. 反射：加连线 / 连线悬停高亮右键删除 / 同侧拒绝
	{
		a := e.app()
		e.clickNote(a, chart.SideRed, 0, false, 1000)
		e.clickNote(a, chart.SideBlue, 2, false, 1200)
		a.State.Tool = ui.ToolReflect
		rx, ry := e.noteXY(a, chart.SideRed, 0, false, 1000)
		bx, by := e.noteXY(a, chart.SideBlue, 2, false, 1200)
		click(a, rx, ry)
		click(a, bx, by)
		check("反射工具连接异侧音符", len(a.State.Links) == 1 && a.State.Links[0].From == a.State.Notes[0].ID && a.State.Links[0].To == a.State.Notes[1].ID, fmt.Sprintf("%+v", a.State.Links))
		// 悬停到曲线中点
		lx1 := float64(rx - e.fieldL)
		ly1 := float64(ry - e.fieldT)
		lx2 := float64(bx - e.fieldL)
		ly2 := float64(by - e.fieldT)
		cx := (lx1 + lx2) / 2
		cy := (ly1+ly2)/2 - math.Min(46, math.Abs(lx1-lx2)*0.12+18)
		mx := (lx1 + 2*cx + lx2) / 4
		my := (ly1 + 2*cy + ly2) / 4
		a.MouseMove(e.fieldL+float32(mx), e.fieldT+float32(my))
		rclick(a, e.fieldL+float32(mx), e.fieldT+float32(my))
		check("悬停连线右键删除", len(a.State.Links) == 0, fmt.Sprintf("%+v", a.State.Links))
	}

	// 8. 速度工具拖动 40px=0.5
	{
		a := e.app()
		a.State.Tool = ui.ToolNote
		e.clickNote(a, chart.SideRed, 1, false, 1000)
		note := a.State.Notes[0]
		base := chart.SpeedOfNote(note.Time, note.Fly, a.State.BPMEvents, 2400, nil)
		a.State.Tool = ui.ToolSpeed
		sx, sy := e.noteXY(a, chart.SideRed, 1, false, 1000)
		a.MouseMove(sx, sy)
		a.MouseDown(sx, sy, 0, 0)
		a.MouseMove(sx+80, sy-10) // dx-dy = 90 → steps 2
		a.MouseUp(sx+80, sy-10, 0, 0)
		note = a.State.Notes[0]
		expNum := chart.SpeedNumAfterDrag(base.Num, 80, -10)
		expFly := chart.FractionToMs(expNum, 4, chart.BpmAt(a.State.BPMEvents, note.Time))
		check("速度工具拖动", note.Fly != nil && approx(*note.Fly, expFly, 0.01) && len(a.State.Selected) == 1, fmt.Sprintf("fly=%v want=%v base=%v num=%v", *note.Fly, expFly, base.Num, expNum))
	}

	// 9. 滚轮滚动 / Ctrl+滚轮缩放 / 方向键微调
	{
		a := e.app()
		fx, fy := e.fieldL+float32(chart.MainLaneX(chart.SideRed, 3, chart.LayoutClassic)), e.fieldT+300
		a.Wheel(120, fx, fy, 0)
		check("滚轮向上=向前滚动", a.State.Now > 0, fmt.Sprintf("now=%v", a.State.Now))
		upNow := a.State.Now
		a.Wheel(-120, fx, fy, 0)
		check("滚轮向下=回到更早", a.State.Now < upNow, fmt.Sprintf("now=%v up=%v", a.State.Now, upNow))
		a.State.Now = 0
		a.Wheel(120, fx, fy, win32.MK_CONTROL)
		check("Ctrl+滚轮向上放大 1.25×", approx(a.State.Zoom, 1.25, 1e-6), fmt.Sprintf("zoom=%v", a.State.Zoom))
		a.Wheel(-120, fx, fy, win32.MK_CONTROL)
		check("Ctrl+滚轮向下缩小回 1×", approx(a.State.Zoom, 1, 1e-6), fmt.Sprintf("zoom=%v", a.State.Zoom))
		for i := 0; i < 8; i++ {
			a.Wheel(120, fx, fy, win32.MK_CONTROL)
		}
		check("缩放上限 4×", approx(a.State.Zoom, 4, 1e-6), fmt.Sprintf("zoom=%v", a.State.Zoom))
		for i := 0; i < 20; i++ {
			a.Wheel(-120, fx, fy, win32.MK_CONTROL)
		}
		check("缩放下限 0.25×", approx(a.State.Zoom, 0.25, 1e-6), fmt.Sprintf("zoom=%v", a.State.Zoom))
		a.State.Zoom = 1
		a.State.Now = 0
		key(a, 0x27, 0)
		check("→ 微调 +200ms", approx(a.State.Now, 200, 1e-6), fmt.Sprintf("now=%v", a.State.Now))
		key(a, 0x27, win32.MK_SHIFT)
		check("Shift+→ 微调 +1000ms", approx(a.State.Now, 1200, 1e-6), fmt.Sprintf("now=%v", a.State.Now))
		key(a, 0x25, 0)
		check("← 微调 -200ms", approx(a.State.Now, 1000, 1e-6), fmt.Sprintf("now=%v", a.State.Now))
	}

	// 10. 工具栏按钮：量化 / 工具 / 复选框 / 底部缩放
	{
		a := e.app()
		e.metaClick(a, 0, 0) // 1/2
		check("工具栏点击量化 1/2", a.State.Quant == 2, fmt.Sprintf("quant=%d", a.State.Quant))
		e.toolClick(a, 0) // 选择
		check("工具栏点击切换到选择工具", a.State.Tool == ui.ToolSelect, fmt.Sprintf("tool=%s", a.State.Tool))
		e.toolClick(a, 6) // 速度（第 4 行第 1 列）
		check("工具栏点击切换到速度工具", a.State.Tool == ui.ToolSpeed, fmt.Sprintf("tool=%s", a.State.Tool))
		// 底部缩小按钮
		footH := e.bw + 20 + 22
		footY := e.h - footH
		footW := 250 - e.bw
		groupW := float32(22 + 6 + 38 + 6 + 22)
		gx := footW - 12 - groupW
		gy := footY + e.bw + 10
		click(a, gx+11, gy+11)
		check("底栏缩小按钮", approx(a.State.Zoom, 0.8, 1e-6), fmt.Sprintf("zoom=%v", a.State.Zoom))
		click(a, gx+22+6+38+6+11, gy+11)
		check("底栏放大按钮", approx(a.State.Zoom, 1, 1e-6), fmt.Sprintf("zoom=%v", a.State.Zoom))
	}

	if len(failures) > 0 {
		fmt.Printf("\n%d 项失败：\n%s\n", len(failures), strings.Join(failures, "\n"))
		os.Exit(1)
	}
	fmt.Println("\nALL P5 SCRIPTED INTERACTIONS PASSED")
}

func (e *env) clickNote(a *ui.App, side chart.Side, lane int, top bool, t float64) {
	x, y := e.noteXY(a, side, lane, top, t)
	click(a, x, y)
}

