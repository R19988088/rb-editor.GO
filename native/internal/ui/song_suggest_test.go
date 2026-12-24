package ui

import "testing"

// 歌曲信息弹窗：难度等级 1–15 快捷建议（网页版 datalist 对齐）。
func TestSongLevelSuggestions(t *testing.T) {
	a := newFixTestApp(t)
	a.openSongDialog()
	a.Render()
	m := a.modal
	if m == nil || m.kind != modalSong || len(m.fieldBoxes) != 12 {
		t.Fatalf("song dialog layout missing: %+v", m)
	}

	// 弹窗内悬停提示：难度字段 / 只读 BPM 字段
	hb := m.fieldBoxes[9]
	a.modalMouseMove((hb.L+hb.R)/2, (hb.T+hb.B)/2)
	if a.uiTip != "可直接输入任意数字；下拉列表 1–15 只是快捷选择" {
		t.Fatalf("difficulty field tip=%q", a.uiTip)
	}
	rb := m.fieldBoxes[1]
	a.modalMouseMove((rb.L+rb.R)/2, (rb.T+rb.B)/2)
	if a.uiTip != "由谱面 BPM 推导，不可编辑" {
		t.Fatalf("readonly bpm tip=%q", a.uiTip)
	}
	a.modalMouseMove(m.panel.L+2, m.panel.T+2)
	if a.uiTip != "" {
		t.Fatalf("blank modal area tip should clear, got %q", a.uiTip)
	}

	// 聚焦 Basic（第 4 行第 1 格，布局下标 9 / focus 7）
	basic := m.fieldBoxes[9]
	a.modalMouseDown((basic.L+basic.R)/2, (basic.T+basic.B)/2, 0)
	if m.focus != 7 || !m.suggestOpen {
		t.Fatalf("basic focus=%d suggestOpen=%v", m.focus, m.suggestOpen)
	}
	a.Render()
	sg := a.songSuggestGeometry(m)
	if !sg.ok || sg.box.W() <= 0 {
		t.Fatalf("suggest popup not shown: %+v", sg)
	}
	if sg.box.T < m.body.T-1 || sg.box.B > m.foot.T+1 {
		t.Fatalf("suggest popup out of body: box=%+v body=%+v footT=%v", sg.box, m.body, m.foot.T)
	}
	// 点击最后一个建议「15」
	c15 := sg.cells[14]
	a.modalMouseDown((c15.L+c15.R)/2, (c15.T+c15.B)/2, 0)
	if got := m.sBasic.String(); got != "15" {
		t.Fatalf("basic after suggestion click=%q want 15", got)
	}
	if m.suggestOpen {
		t.Fatal("suggest should close after picking a value")
	}

	// 聚焦 Medium，选择建议「1」
	a.Render()
	med := m.fieldBoxes[10]
	a.modalMouseDown((med.L+med.R)/2, (med.T+med.B)/2, 0)
	if m.focus != 8 || !m.suggestOpen {
		t.Fatalf("medium focus=%d open=%v", m.focus, m.suggestOpen)
	}
	a.Render()
	sg = a.songSuggestGeometry(m)
	c1 := sg.cells[0]
	a.modalMouseDown((c1.L+c1.R)/2, (c1.T+c1.B)/2, 0)
	if got := m.sMedium.String(); got != "1" {
		t.Fatalf("medium after suggestion click=%q want 1", got)
	}

	// 仍可键入任意数字（不受 1–15 限制）
	a.Render()
	hard := m.fieldBoxes[11]
	a.modalMouseDown(hard.L+2, hard.T-10, 0) // 点标签聚焦并全选
	if m.focus != 9 || !m.suggestOpen {
		t.Fatalf("hard focus=%d open=%v", m.focus, m.suggestOpen)
	}
	m.sHard.SetText("")
	a.modalChar('7')
	a.modalChar('.')
	a.modalChar('5')
	if got := m.sHard.String(); got != "7.5" || !m.suggestOpen {
		t.Fatalf("hard typed=%q open=%v", got, m.suggestOpen)
	}

	// Esc 只收起建议，不关闭弹窗
	a.modalKeyDown(0x1B, 0)
	if a.modal == nil || m.suggestOpen {
		t.Fatalf("esc should only dismiss suggest: modal=%v open=%v", a.modal != nil, m.suggestOpen)
	}

	// Tab 切到非难度字段时不展开，切回难度字段时展开
	m.focus = 6             // 作者罗马字
	a.modalKeyDown(0x09, 0) // → focus 7 Basic
	if m.focus != 7 || !m.suggestOpen {
		t.Fatalf("tab to basic: focus=%d open=%v", m.focus, m.suggestOpen)
	}
	a.modalKeyDown(0x09, 0) // → focus 8 Medium
	if m.focus != 8 || !m.suggestOpen {
		t.Fatalf("tab to medium: focus=%d open=%v", m.focus, m.suggestOpen)
	}
}
