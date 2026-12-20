package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
	"rbeditor/internal/win32"
)

// TestRightPanelEditAndOffset 右侧栏：歌曲信息字段实时写回工程、偏移补偿默认 70、失焦/回车提交。
func TestRightPanelEditAndOffset(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	a.Render()

	if a.State.Delay != 70 {
		t.Fatalf("default delay=%v want 70", a.State.Delay)
	}
	rp := a.rpLayout(c)
	if got := a.rpInputs[rpOffsetIdx].String(); got != "70" {
		t.Fatalf("offset input text=%q want 70", got)
	}

	// 曲名：点标签聚焦全选 → 输入 → 实时写回 meta 与 SongTitle
	box := rp.boxes[1]
	a.MouseDown(box.L+10, rp.labelYs[1]+4, 0, 0)
	if a.rpFocus != 1 {
		t.Fatalf("title focus=%d want 1", a.rpFocus)
	}
	for _, r := range "新歌名" {
		a.Char(r)
	}
	a.KeyDown(vkReturn, 0)
	if a.rpFocus != -1 {
		t.Fatalf("title focus after enter=%d", a.rpFocus)
	}
	if a.project.meta.Info.Title == nil || *a.project.meta.Info.Title != "新歌名" {
		t.Fatalf("meta title=%v", a.project.meta.Info.Title)
	}
	if a.State.SongTitle != "新歌名" {
		t.Fatalf("SongTitle=%q", a.State.SongTitle)
	}
	if !a.State.Dirty {
		t.Fatalf("dirty should be set after editing title")
	}

	// 只读字段（最低 BPM）点击不进入编辑
	rbBox := rp.boxes[5]
	a.MouseDown(rbBox.L+10, rp.labelYs[5]+4, 0, 0)
	if a.rpFocus != -1 {
		t.Fatalf("readonly bpm field should not focus, got %d", a.rpFocus)
	}

	// 谱面 offset 字段：默认 62（音符区域起点 / 判定线距舞台底部高度 px）；
	// 单击不编辑，双击进入文本编辑后提交 180（上下移动音符，不影响音频位置）
	if got := a.rpInputs[rpChartOffsetIdx].String(); got != "62" {
		t.Fatalf("chart offset field=%q want 62", got)
	}
	offBox := rp.boxes[rpChartOffsetIdx]
	ox, oy := offBox.L+20, (offBox.T+offBox.B)/2
	a.MouseDown(ox, oy, 0, 0)
	a.MouseUp(ox, oy, 0, 0)
	if a.rpFocus != -1 {
		t.Fatalf("单击不应进入编辑: focus=%d", a.rpFocus)
	}
	a.MouseDown(ox, oy, 0, 0)
	a.MouseUp(ox, oy, 0, 0)
	if a.rpFocus != rpChartOffsetIdx {
		t.Fatalf("双击后 chart offset focus=%d want %d", a.rpFocus, rpChartOffsetIdx)
	}
	for _, r := range "180" {
		a.Char(r)
	}
	if a.State.NoteOffset != 62 {
		t.Fatalf("chart offset 提交前不应生效: %v", a.State.NoteOffset)
	}
	a.KeyDown(vkReturn, 0)
	if a.rpFocus != -1 || a.State.NoteOffset != 180 {
		t.Fatalf("chart offset commit focus=%d noteOffset=%v want 180", a.rpFocus, a.State.NoteOffset)
	}
	if got := a.rpInputs[rpChartOffsetIdx].String(); got != "180" {
		t.Fatalf("chart offset field after commit=%q want 180", got)
	}
	if !a.Undo() || a.State.NoteOffset != 62 {
		t.Fatalf("undo chart offset: noteOffset=%v want 62", a.State.NoteOffset)
	}
	if !a.Redo() || a.State.NoteOffset != 180 {
		t.Fatalf("redo chart offset: noteOffset=%v want 180", a.State.NoteOffset)
	}
}

// TestStageAdaptiveLayout 右侧栏占位后舞台宽度不足 1124 时横向缩放填满，不会溢出到右侧栏。
func TestStageAdaptiveLayout(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	c.w = 1200
	g := a.stageLayout(c)
	if g.stageW != 1200-tbW-rbW {
		t.Fatalf("stageW=%v want %v", g.stageW, 1200-tbW-rbW)
	}
	if g.fs >= 1 || math.Abs(float64(g.fs-g.stageW/g.fieldW)) > 1e-6 {
		t.Fatalf("fs=%v stageW=%v", g.fs, g.stageW)
	}
	if g.fieldRScreen > g.stageX+g.stageW+0.01 {
		t.Fatalf("field overflows stage: right=%v stageRight=%v", g.fieldRScreen, g.stageX+g.stageW)
	}
	if g.fieldRScreen <= 1200-rbW-1 {
		t.Fatalf("field should reach panel gap: right=%v panelX=%v", g.fieldRScreen, 1200-rbW)
	}
	// 大窗口：不放大，保持 1:1 居中
	c.w = 2200
	g = a.stageLayout(c)
	if g.fs != 1 {
		t.Fatalf("wide window fs=%v want 1", g.fs)
	}
	if math.Abs(float64(g.stageX+(g.stageW-g.fieldW)/2-g.fieldL)) > 0.01 {
		t.Fatalf("wide window field not centered: fieldL=%v", g.fieldL)
	}
	// 鼠标换算：屏幕 → field 设计坐标
	mx, _ := fieldLocal(g, g.fieldL+100, g.fieldT+50)
	if math.Abs(float64(mx-100)) > 0.01 {
		t.Fatalf("fieldLocal fs=1 mx=%v", mx)
	}
	c.w = 1200
	g = a.stageLayout(c)
	mx, my := fieldLocal(g, g.fieldL+100*g.fs, g.fieldT+50*g.fs)
	if math.Abs(float64(mx-100)) > 0.01 || math.Abs(float64(my-50)) > 0.01 {
		t.Fatalf("fieldLocal scaled=(%v,%v) want (100,50)", mx, my)
	}
	// 等比缩放：设计高度按 1/fs 放大，屏幕高度仍占满 stage 可用区域，且 x/y 同系数（不产生椭圆）
	if math.Abs(float64(g.fieldH*g.fs-(g.stageH-g.legendH-g.transportH))) > 0.01 {
		t.Fatalf("scaled field height=%v want %v", g.fieldH*g.fs, g.stageH-g.legendH-g.transportH)
	}
	if math.Abs(float64(g.legendY-(g.stageY+g.fieldH*g.fs))) > 0.01 {
		t.Fatalf("legendY=%v not at scaled field bottom", g.legendY)
	}
}

// TestMeterSelectAndEdit 点击小节线 → 选中分段并在左侧拍号卡片修改拍号（5/4、1/6），撤销可还原。
func TestMeterSelectAndEdit(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	a.State.BPMEvents = []chart.BpmEvent{{Time: 0, Bpm: 120}}
	a.State.Notes = nil
	a.State.Selected = nil
	a.State.Now = 4000 // 第 3 小节起点（120bpm 下 4 拍 = 2000ms）正好在判定线上

	ly := a.barLineLocalY(g, 3)
	if math.Abs(float64(ly-g.judgeY)) > 0.01 {
		t.Fatalf("bar3 line y=%v want judgeY=%v", ly, g.judgeY)
	}
	x := g.fieldL + 30*g.fs
	y := g.fieldT + ly*g.fs
	a.MouseDown(x, y, 0, 0)
	a.MouseUp(x, y, 0, 0)
	if a.selBar != 2 {
		t.Fatalf("selBar=%d want 2", a.selBar)
	}
	c = newCanvas(a, a.r)
	d := a.tbDims(c)
	if !d.hasMeter {
		t.Fatalf("meter card should be visible when bar selected")
	}
	a.Render() // 让工具栏布局刷新 meterBoxes 与输入框几何
	if a.meterBoxes[0].W() <= 0 || a.meterBoxes[1].W() <= 0 {
		t.Fatalf("meter input boxes not laid out: %+v", a.meterBoxes)
	}

	// 分子改为 5 → 第 3 小节起 5/4
	b1 := a.meterBoxes[0]
	a.MouseDown((b1.L+b1.R)/2, (b1.T+b1.B)/2, 0, 0)
	if a.meterFocus != 1 {
		t.Fatalf("meter num focus=%d want 1", a.meterFocus)
	}
	a.Char('5')
	if num, den := chart.MeterAt(a.State.Meters, 3); num != 5 || den != 4 {
		t.Fatalf("after num edit meter@3=%d/%d want 5/4", num, den)
	}
	if num, den := chart.MeterAt(a.State.Meters, 2); num != 4 || den != 4 {
		t.Fatalf("bar 2 meter should stay 4/4, got %d/%d", num, den)
	}
	// 分母改为 6 → 5/6
	b2 := a.meterBoxes[1]
	a.MouseDown((b2.L+b2.R)/2, (b2.T+b2.B)/2, 0, 0)
	if a.meterFocus != 2 {
		t.Fatalf("meter den focus=%d want 2", a.meterFocus)
	}
	a.Char('6')
	if num, den := chart.MeterAt(a.State.Meters, 3); num != 5 || den != 6 {
		t.Fatalf("after den edit meter@3=%d/%d want 5/6", num, den)
	}
	// 分子改为 1 → 1/6（一小节 2/3 拍）
	a.MouseDown((b1.L+b1.R)/2, (b1.T+b1.B)/2, 0, 0)
	a.Char('1')
	if num, den := chart.MeterAt(a.State.Meters, 3); num != 1 || den != 6 {
		t.Fatalf("after num=1 meter@3=%d/%d want 1/6", num, den)
	}
	if b := chart.BeatsPerBar(1, 6); math.Abs(b-2.0/3.0) > 1e-9 {
		t.Fatalf("beats 1/6=%v want 2/3", b)
	}
	// Enter 失焦，卡片仍在（分段选中保持）
	a.KeyDown(vkReturn, 0)
	if a.meterFocus != 0 || a.selBar != 2 {
		t.Fatalf("after enter meterFocus=%d selBar=%d", a.meterFocus, a.selBar)
	}
	// Esc 取消分段选中
	a.KeyDown(win32.VK_ESCAPE, 0)
	if a.selBar != -1 {
		t.Fatalf("esc should clear bar selection, got %d", a.selBar)
	}
	if a.tbDims(c).hasMeter {
		t.Fatalf("meter card should hide after clearing selection")
	}
	// 撤销回到 4/4 铺满
	a.Undo()
	if len(a.State.Meters) != 0 {
		t.Fatalf("undo should restore default 4/4, got %+v", a.State.Meters)
	}
	if num, den := chart.MeterAt(a.State.Meters, 3); num != 4 || den != 4 {
		t.Fatalf("after undo meter@3=%d/%d", num, den)
	}
}

// TestBarDragStretch Ctrl+拖拽小节线：拉伸小节、重算 BPM、音符按比例缩放/后续平移，Esc 可取消。
func TestBarDragStretch(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	a.State.BPMEvents = []chart.BpmEvent{{Time: 0, Bpm: 120}}
	a.State.Meters = nil
	a.State.Notes = []chart.MNote{
		{ID: "n1", Kind: chart.KindNote, Time: 1500},
		{ID: "n2", Kind: chart.KindNote, Time: 2500},
		{ID: "n3", Kind: chart.KindNote, Time: 4500},
	}
	a.State.Selected = nil
	a.State.Now = 2000 // 第 2 小节起点线在判定线处
	px := a.pxPerMs()

	x := g.fieldL + 20*g.fs
	y0 := g.fieldT + a.barLineLocalY(g, 2)*g.fs
	a.MouseDown(x, y0, 0, win32.MK_CONTROL)
	if a.barDrag == nil {
		t.Fatalf("ctrl+drag on bar line should start barDrag")
	}
	if a.selBar != 1 {
		t.Fatalf("dragging bar 2 line should select bar 2, got selBar=%d", a.selBar)
	}
	// 向上拖 100px → 结束时间推后 100/px ms
	dragPx := float32(100)
	a.MouseMove(x, y0-dragPx)
	bd := a.barDrag
	if bd == nil || !bd.moved {
		t.Fatalf("barDrag should be moved")
	}
	wantEnd := chart.SnapTime([]chart.BpmEvent{{Time: 0, Bpm: 120}}, 2000+float64(dragPx/g.fs)/px, 16)
	if math.Abs(bd.newEnd-wantEnd) > 1e-6 {
		t.Fatalf("newEnd=%v want %v", bd.newEnd, wantEnd)
	}
	wantBpm := math.Round(4*60000/wantEnd*1000) / 1000
	if math.Abs(a.State.BPMEvents[0].Bpm-wantBpm) > 1e-6 {
		t.Fatalf("bpm=%v want %v", a.State.BPMEvents[0].Bpm, wantBpm)
	}
	byID := map[string]float64{}
	for _, n := range a.State.Notes {
		byID[n.ID] = n.Time
	}
	wantN1 := math.Round(1500*(wantEnd/2000)*1000) / 1000
	if math.Abs(byID["n1"]-wantN1) > 0.01 {
		t.Fatalf("n1 time=%v want %v (scaled inside bar)", byID["n1"], wantN1)
	}
	delta := wantEnd - 2000
	if math.Abs(byID["n2"]-(2500+delta)) > 0.01 || math.Abs(byID["n3"]-(4500+delta)) > 0.01 {
		t.Fatalf("later notes should shift by %v: n2=%v n3=%v", delta, byID["n2"], byID["n3"])
	}
	a.MouseUp(x, y0-dragPx, 0, 0)
	if a.barDrag != nil {
		t.Fatalf("barDrag should end on mouseup")
	}
	// 撤销恢复
	a.Undo()
	if math.Abs(a.State.Notes[0].Time-1500) > 0.01 || math.Abs(a.State.Notes[1].Time-2500) > 0.01 || math.Abs(a.State.Notes[2].Time-4500) > 0.01 {
		t.Fatalf("undo notes=%+v", a.State.Notes)
	}
	if len(a.State.BPMEvents) != 1 || a.State.BPMEvents[0].Bpm != 120 {
		t.Fatalf("undo bpm=%+v", a.State.BPMEvents)
	}

	// Esc 取消拖拽：状态与历史完全还原
	hPast := len(a.hist().past)
	a.MouseDown(x, y0, 0, win32.MK_CONTROL)
	if a.barDrag == nil {
		t.Fatalf("second drag should start")
	}
	a.MouseMove(x, y0-dragPx*0.5)
	if !a.barDrag.moved {
		t.Fatalf("second drag should move")
	}
	a.KeyDown(win32.VK_ESCAPE, 0)
	if a.barDrag != nil {
		t.Fatalf("esc should cancel barDrag")
	}
	if len(a.hist().past) != hPast {
		t.Fatalf("cancel should not leave history: past=%d want %d", len(a.hist().past), hPast)
	}
	if a.State.Notes[0].Time != 1500 || len(a.State.BPMEvents) != 1 || a.State.BPMEvents[0].Bpm != 120 {
		t.Fatalf("cancel should restore notes/bpm: %+v %+v", a.State.Notes, a.State.BPMEvents)
	}
	a.MouseUp(x, y0, 0, 0)
}

// TestLoadAudioFromPathAndDrop 生成一个短 WAV，验证右侧栏路径载入与拖拽载入（DropFiles）都能替换工程音频。
func TestLoadAudioFromPathAndDrop(t *testing.T) {
	a := newFixTestApp(t)
	// 0.4s 立体声 16bit WAV
	const sr = 44100
	n := sr * 2 / 5
	var buf []byte
	le32 := func(v uint32) {
		buf = append(buf, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	}
	le16 := func(v uint16) {
		buf = append(buf, byte(v), byte(v>>8))
	}
	dataLen := uint32(n * 4)
	buf = append(buf, 'R', 'I', 'F', 'F')
	le32(36 + dataLen)
	buf = append(buf, 'W', 'A', 'V', 'E', 'f', 'm', 't', ' ')
	le32(16)
	le16(1) // PCM
	le16(2) // 声道
	le32(sr)
	le32(sr * 4)
	le16(4)
	le16(16)
	buf = append(buf, 'd', 'a', 't', 'a')
	le32(dataLen)
	for i := 0; i < n; i++ {
		v := int16(8000 * math.Sin(2*math.Pi*440*float64(i)/sr))
		buf = append(buf, byte(v), byte(v>>8), byte(v), byte(v>>8))
	}
	path := filepath.Join(t.TempDir(), "test tone.wav")
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}

	// 1) 路径输入载入
	if !a.loadAudioFromPath(path) {
		t.Fatalf("loadAudioFromPath should accept wav")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if a.Tick() && a.State.HasAudio {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !a.State.HasAudio || a.State.Waveform == nil {
		t.Fatalf("audio not loaded from path: has=%v wf=%v", a.State.HasAudio, a.State.Waveform)
	}
	if a.State.Waveform.Duration < 0.3 || a.State.Waveform.Duration > 0.6 {
		t.Fatalf("wav waveform duration=%v want ~0.4s", a.State.Waveform.Duration)
	}
	if a.project.audioPath != path || a.project.audioName != "test tone.m4a" {
		t.Fatalf("audio path/name=%q/%q", a.project.audioPath, a.project.audioName)
	}
	if len(a.project.audioBytes) == 0 || !a.State.Dirty {
		t.Fatalf("project audio bytes or dirty not set")
	}
	if issue := audio.GameAudioIssue(a.project.audioBytes); issue != "" {
		t.Fatalf("wav should be transcoded to game M4A, issue=%q", issue)
	}

	// 2) 拖拽载入（DropFiles）：换成另一份 WAV 生效并更新路径框
	path2 := filepath.Join(t.TempDir(), "dropped.wav")
	if err := os.WriteFile(path2, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	a.State.HasAudio = false
	a.DropFiles([]string{path2})
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if a.Tick() && a.State.HasAudio {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !a.State.HasAudio {
		t.Fatalf("dropped audio not loaded")
	}
	if a.project.audioPath != path2 || a.project.audioName != "dropped.m4a" {
		t.Fatalf("after drop audio path/name=%q/%q", a.project.audioPath, a.project.audioName)
	}
	if issue := audio.GameAudioIssue(a.project.audioBytes); issue != "" {
		t.Fatalf("dropped wav should be transcoded to game M4A, issue=%q", issue)
	}
	if a.rpInputs[rpAudioIdx].String() != path2 {
		t.Fatalf("audio path input=%q want %q", a.rpInputs[rpAudioIdx].String(), path2)
	}

	// 3) 非音频文件：拒绝并保留原音频
	bad := filepath.Join(t.TempDir(), "fake.m4a")
	if err := os.WriteFile(bad, []byte("this is not audio data"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.State.HasAudio = false
	a.DropFiles([]string{bad})
	if a.Tick() && a.State.HasAudio {
		t.Fatalf("non-audio file should not load")
	}
	if a.project.audioPath != path2 {
		t.Fatalf("rejected file must keep previous audio, got %q", a.project.audioPath)
	}
}

// TestSniffAudio 音频格式嗅探：接受 M4A/AAC 容器、Ogg 与 WAV。
func TestSniffAudio(t *testing.T) {
	if !sniffAudio([]byte("\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00")) {
		t.Fatalf("m4a header should be accepted")
	}
	if !sniffAudio([]byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")) {
		t.Fatalf("ogg header should be accepted")
	}
	if !sniffAudio([]byte("fLaC\x00\x00\x00\x22\x10\x00\x10\x00")) {
		t.Fatalf("flac header should be accepted")
	}
	if !sniffAudio([]byte("ID3\x04\x00\x00\x00\x00\x00\x00\xff\xfb")) {
		t.Fatalf("mp3 ID3 header should be accepted")
	}
	if !sniffAudio([]byte{0xFF, 0xFB, 0x90, 0x00, 0, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("mp3 frame sync header should be accepted")
	}
	// ADTS AAC（0xFFF1…，layer=00）不是 MP3 帧同步，不应被当成 MP3 接受
	if sniffAudio([]byte{0xFF, 0xF1, 0x50, 0x80, 0, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("adts aac should not be sniffed as mp3")
	}
	if !sniffAudio([]byte("RIFF\x24\x00\x00\x00WAVEfmt ")) {
		t.Fatalf("wav header should be accepted")
	}
	if sniffAudio([]byte("short")) {
		t.Fatalf("tiny data should be rejected")
	}
}

// TestLoadOggFromPath 路径输入载入 Ogg Vorbis（夹具为 ffmpeg 生成的 0.5s 440Hz 立体声）。
func TestLoadOggFromPath(t *testing.T) {
	fixture, err := filepath.Abs(filepath.Join("..", "audio", "testdata", "tone_vorbis.ogg"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("ogg fixture missing: %v", err)
	}
	a := newFixTestApp(t)
	if !a.loadAudioFromPath(fixture) {
		t.Fatalf("loadAudioFromPath should accept ogg")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if a.Tick() && a.State.HasAudio {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !a.State.HasAudio || a.State.Waveform == nil {
		t.Fatalf("ogg audio not loaded: has=%v wf=%v", a.State.HasAudio, a.State.Waveform)
	}
	if a.State.Waveform.Duration < 0.4 || a.State.Waveform.Duration > 0.7 {
		t.Fatalf("ogg waveform duration=%v want ~0.5s", a.State.Waveform.Duration)
	}
	if a.project.audioName != "tone_vorbis.m4a" || len(a.project.audioBytes) == 0 {
		t.Fatalf("project audio not updated: name=%q bytes=%d", a.project.audioName, len(a.project.audioBytes))
	}
	// Ogg 载入后工程里保存的是转为游戏格式的 M4A（AAC-LC 44.1kHz 立体声 mp42）
	if issue := audio.GameAudioIssue(a.project.audioBytes); issue != "" {
		t.Fatalf("project audio should be game-compatible M4A, issue=%q", issue)
	}
	dec, err := audio.DecodeAudio(a.project.audioBytes)
	if err != nil {
		t.Fatalf("transcoded m4a decode: %v", err)
	}
	if dec.SampleRate != 44100 || len(dec.Channels) != 2 || dec.Duration() < 0.45 || dec.Duration() > 0.65 {
		t.Fatalf("transcoded m4a params: rate=%d ch=%d dur=%.3f", dec.SampleRate, len(dec.Channels), dec.Duration())
	}
}

// TestExportWarnsNonGameBgm 导出校验：bgm 会用非游戏格式音频时给出警告（按项目文档 §8.4），
// 转成游戏兼容 M4A 后警告消失。
func TestExportWarnsNonGameBgm(t *testing.T) {
	a := newFixTestApp(t)
	ogg, err := os.ReadFile(filepath.Join("..", "audio", "testdata", "tone_vorbis.ogg"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	a.project.audioBytes = ogg
	a.project.base = nil
	a.project.raw = nil
	hasWarn := func() bool {
		for _, is := range a.exportIssues() {
			if is.Level == "warn" && strings.Contains(is.Text, "bgm 不符合游戏音频要求") {
				return true
			}
		}
		return false
	}
	if !hasWarn() {
		t.Fatalf("expected bgm warning for ogg audio")
	}
	dec, err := audio.DecodeAudio(ogg)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := audio.EncodeGameM4A(dec)
	if err != nil {
		t.Fatal(err)
	}
	a.project.audioBytes = enc
	if hasWarn() {
		t.Fatalf("game M4A audio should not warn")
	}
}

// TestLoadCommonFormatsConvert 拖拽/路径载入常见音频（MP3、FLAC）：解码后自动转为游戏标准 M4A 存入工程。
func TestLoadCommonFormatsConvert(t *testing.T) {
	for _, name := range []string{"tone.mp3", "tone.flac"} {
		fixture, err := filepath.Abs(filepath.Join("..", "audio", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(fixture); err != nil {
			t.Skipf("fixture missing: %v", err)
		}
		a := newFixTestApp(t)
		if !a.loadAudioFromPath(fixture) {
			t.Fatalf("%s: loadAudioFromPath should accept", name)
		}
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if a.Tick() && a.State.HasAudio {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !a.State.HasAudio || a.State.Waveform == nil {
			t.Fatalf("%s: audio not loaded (toast=%q)", name, a.toastText)
		}
		wantName := strings.TrimSuffix(name, filepath.Ext(name)) + ".m4a"
		if a.project.audioName != wantName {
			t.Fatalf("%s: audioName=%q want %q", name, a.project.audioName, wantName)
		}
		if issue := audio.GameAudioIssue(a.project.audioBytes); issue != "" {
			t.Fatalf("%s: project audio not game M4A: %q", name, issue)
		}
		if !strings.Contains(a.toastText, "已转为游戏 M4A") {
			t.Fatalf("%s: toast=%q want converted hint", name, a.toastText)
		}
		dec, err := audio.DecodeAudio(a.project.audioBytes)
		if err != nil || dec.SampleRate != 44100 || len(dec.Channels) != 2 {
			t.Fatalf("%s: transcoded m4a invalid: %v", name, err)
		}
		if d := a.State.Waveform.Duration; d < 0.4 || d > 0.8 {
			t.Fatalf("%s: waveform duration=%.3f want ~0.5s", name, d)
		}
	}
}
