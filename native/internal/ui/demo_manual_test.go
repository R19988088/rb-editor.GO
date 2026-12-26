package ui

import (
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoManualPlayDefaultAndToggle 校验 2026-12-26 需求：
//   - 进入演示默认关闭自动演奏（manual=true，本地事件待判）；
//   - 在正确位置/时刻点击 → JUST 命中；不点 → 超时 MISS；
//   - 菜单开关重新开启自动后，剩余事件自动按 JUST 结算。
func TestDemoManualPlayDefaultAndToggle(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = demoTestNotes()
	a.Render()
	c := newCanvas(a, a.r)
	btn := a.demoButtonRect(c)
	clickAt(a, (btn.L+btn.R)/2, (btn.T+btn.B)/2)
	d := a.demo
	if d == nil || !d.active {
		t.Fatalf("未进入演示")
	}
	if !d.manual || d.autoPlayEnabled() {
		t.Fatalf("进入演示应默认手动模式（自动演奏关闭）: manual=%v", d.manual)
	}
	if len(d.manualPend) != len(d.hits) {
		t.Fatalf("manualPend 未初始化: %d vs hits=%d", len(d.manualPend), len(d.hits))
	}
	// 找第一个本地待判事件（可能前面有 CPU 事件）。
	firstLocal := -1
	for j := d.hitIdx; j < len(d.hits); j++ {
		if !d.hits[j].cpu && d.manualPend[j] {
			firstLocal = j
			break
		}
	}
	if firstLocal < 0 {
		t.Fatalf("没有本地待判事件")
	}
	ev := d.hits[firstLocal]
	L := a.demoLayoutNow()
	// 先把时间推进到该事件时刻（前面的 CPU 事件按自动结算）。
	d.now = ev.t
	a.demoAdvanceHits()
	d.now = ev.t + 10 // 滞后 10ms：JUST 窗内
	o := &d.notes[ev.noteIdx]
	ex, ey := o.head.posAtK(demoClamp01(o.head.kAt(d.now)))
	sx, sy := L.view(ev.side).pt(ex, ey)
	a.MouseDown(sx, sy, 0, 0)
	a.MouseUp(sx, sy, 0, 0)
	if d.hits[firstLocal].judge != demoJudgeJust || d.manualPend[firstLocal] {
		t.Fatalf("点击命中应为 JUST: judge=%v pending=%v", d.hits[firstLocal].judge, d.manualPend[firstLocal])
	}
	if d.combo < 1 {
		t.Fatalf("JUST 命中后 combo 应 ≥1，实际 %d", d.combo)
	}
	// 找下一个本地待判事件，不点击 → 超时 MISS。
	nextLocal := -1
	for j := d.hitIdx; j < len(d.hits); j++ {
		if !d.hits[j].cpu && d.manualPend[j] {
			nextLocal = j
			break
		}
	}
	if nextLocal >= 0 {
		d.now = d.hits[nextLocal].t + demoManualLateMS + 20
		a.demoAdvanceHits()
		if d.hits[nextLocal].judge != demoJudgeMiss || d.manualPend[nextLocal] {
			t.Fatalf("未输入应超时 MISS: judge=%v pending=%v", d.hits[nextLocal].judge, d.manualPend[nextLocal])
		}
		if d.combo != 0 {
			t.Fatalf("MISS 后 combo 应清零，实际 %d", d.combo)
		}
	}
	// 菜单开关：重新开启自动演奏 → 剩余本地事件按 JUST 自动结算。
	a.setDemoAutoPlay(true)
	if d.manual || !d.autoPlayEnabled() {
		t.Fatalf("setDemoAutoPlay(true) 后应自动演奏")
	}
	d.now = d.endMS
	a.demoAdvanceHits()
	if d.hitIdx != len(d.hits) {
		t.Fatalf("自动模式下推进到结尾应结算全部事件: hitIdx=%d/%d", d.hitIdx, len(d.hits))
	}
	for j := range d.hits {
		if d.hits[j].cpu {
			continue
		}
		if d.hits[j].judge == demoJudgeMiss && j != nextLocal {
			t.Fatalf("自动模式本地事件 %d 不应 MISS: %v", j, d.hits[j].judge)
		}
	}
	// 关闭自动 → 重新回到手动。
	a.setDemoAutoPlay(false)
	if !d.manual {
		t.Fatalf("setDemoAutoPlay(false) 后应回到手动")
	}
}

// TestDemoAutoBtnInOfficialMenu 校验官方纵向全屏（768×1360）菜单悬浮面板里有「自动演奏」开关，
// 位于框体按钮下方、不溢出面板；控制面板布局平移后按钮有效。
func TestDemoAutoBtnInOfficialMenu(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = demoTestNotes()
	a.State.Difficulty = chart.Hard
	a.demo = &demoState{active: true, phase: demoPlaying, diff: string(chart.Hard), manual: true, skin: demoSkinReflesia, geoReflesia: true}
	cs := &canvas{w: 768, h: 1360}
	CL := a.demoCtrlLayout(cs)
	if CL.autoBtn.h() <= 0 || CL.autoBtn.w() <= 0 {
		t.Fatalf("官方菜单缺少自动演奏开关: %+v", CL.autoBtn)
	}
	if CL.frameStyleBtn.h() > 0 && CL.autoBtn.T < CL.frameStyleBtn.B {
		t.Fatalf("自动演奏开关与框体按钮重叠: auto=%+v frame=%+v", CL.autoBtn, CL.frameStyleBtn)
	}
	if CL.autoBtn.L != CL.howtoBtn.L || CL.autoBtn.R != CL.howtoBtn.R {
		t.Fatalf("自动演奏开关应与其它面板按钮同宽对齐: auto=%+v howto=%+v", CL.autoBtn, CL.howtoBtn)
	}
	if CL.autoBtn.B > 1360 {
		t.Fatalf("自动演奏开关超出窗口: %+v", CL.autoBtn)
	}
	// 点击开关应切换自动演奏状态。
	x, y := (CL.autoBtn.L+CL.autoBtn.R)/2, (CL.autoBtn.T+CL.autoBtn.B)/2
	if !CL.autoBtn.contains(x, y) {
		t.Fatalf("开关中心不在按钮内")
	}
	a.setDemoAutoPlay(true)
	if a.demo.manual {
		t.Fatalf("开关切换后应自动演奏")
	}
	a.setDemoAutoPlay(false)
	if !a.demo.manual {
		t.Fatalf("再次切换后应手动")
	}
}