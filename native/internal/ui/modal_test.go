package ui

import (
	"testing"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

func testApp() *App {
	return &App{State: DefaultState(), hoverTip: ""}
}

// 歌曲信息弹窗：打开时按 info 填充，确定后写回（数字按 Number(...) || 0 语义）。
func TestSongDialogRoundTrip(t *testing.T) {
	a := testApp()
	id := 12.0
	title := "曲名"
	artist := "作者"
	a.project.meta.Info = rb.Info{
		ID: &id, Title: &title, Artist: &artist,
		Levels: &rb.Levels{Basic: 3, Medium: 7, Hard: 11},
	}
	a.State.BPMEvents = []chart.BpmEvent{{Time: 0, Bpm: 128}}
	a.State.Notes = []chart.MNote{{ID: "n1", Time: 1000}}

	a.openSongDialog()
	m := a.modal
	if m == nil || m.kind != modalSong {
		t.Fatal("song dialog not opened")
	}
	if got := m.sID.String(); got != "12" {
		t.Fatalf("id = %q", got)
	}
	if got := m.sTitle.String(); got != "曲名" {
		t.Fatalf("title = %q", got)
	}
	if m.bpmMin != 128 || m.bpmMax != 128 {
		t.Fatalf("bpm range = %v..%v", m.bpmMin, m.bpmMax)
	}

	m.sHard.SetText("15.5")
	m.sBasic.SetText("")
	a.applySongDialog(m)
	info := a.project.meta.Info
	if info.Levels == nil || info.Levels.Hard != 15.5 || info.Levels.Basic != 0 {
		t.Fatalf("levels = %+v", info.Levels)
	}
	if rb.Str(info.Title) != "曲名" || a.State.SongTitle != "曲名" {
		t.Fatalf("title writeback = %q", rb.Str(info.Title))
	}
}

// 弹窗键盘：Tab 在可聚焦输入之间循环；输入只进当前焦点；Esc 与网页版一致不关闭弹窗。
func TestModalKeyboard(t *testing.T) {
	a := testApp()
	a.openSongDialog()
	m := a.modal
	if !a.modalKeyDown(0x09, 0) {
		t.Fatal("tab not handled")
	}
	if m.focus != 0 {
		t.Fatalf("focus = %d", m.focus)
	}
	m.sID.SetText("")
	a.modalChar('7')
	if m.sID.String() != "7" {
		t.Fatalf("id input = %q", m.sID.String())
	}
	a.modalKeyDown(0x09, 0)
	if m.focus != 1 {
		t.Fatalf("focus after 2nd tab = %d", m.focus)
	}
	a.modalChar('测')
	if m.sTitle.String() != "测" {
		t.Fatalf("title input = %q", m.sTitle.String())
	}
	a.modalKeyDown(0x1B, 0)
	if a.modal == nil {
		t.Fatal("esc closed the dialog; web modal has no esc handler")
	}
}

// 导出清单：错误全列、警告最多 8 条（与网页版一致）。
func TestExportRowsCap(t *testing.T) {
	a := testApp()
	m := &modalState{kind: modalExport}
	m.exportIssues = append(m.exportIssues, issueRow{level: "error", text: "e1"})
	m.exportIssues = append(m.exportIssues, issueRow{level: "error", text: "e2"})
	for i := 0; i < 12; i++ {
		m.exportIssues = append(m.exportIssues, issueRow{level: "warn", text: "w"})
	}
	errs, warns := a.exportRows(m)
	if len(errs) != 2 || len(warns) != 8 {
		t.Fatalf("errs=%d warns=%d", len(errs), len(warns))
	}
}

// 下落速度分子：Math.floor + ≥1 + 上限 999。
func TestSpeedCommit(t *testing.T) {
	a := testApp()
	a.State.Place = chart.Placement{Num: 5, Den: 4, Vo: true}
	a.speedCommitText("12.9")
	if a.State.Place.Num != 12 {
		t.Fatalf("num = %v", a.State.Place.Num)
	}
	a.speedCommitText("0")
	if a.State.Place.Num != 12 {
		t.Fatalf("num after invalid = %v", a.State.Place.Num)
	}
	a.speedCommitText("5000")
	if a.State.Place.Num != 999 {
		t.Fatalf("num clamp = %v", a.State.Place.Num)
	}
}

// 分音下拉：5 个固定选项 3/4/6/8/16。
func TestSpeedDens(t *testing.T) {
	want := []int{3, 4, 6, 8, 16}
	if len(speedDens) != len(want) {
		t.Fatalf("dens = %v", speedDens)
	}
	for i := range want {
		if speedDens[i] != want[i] {
			t.Fatalf("dens = %v", speedDens)
		}
	}
}