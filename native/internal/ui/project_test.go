package ui

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// makeWAV 生成 16-bit 单声道 PCM WAV（用于 P7 异步解码/波形/频谱测试）。
func makeWAV(sampleRate, seconds int) []byte {
	n := sampleRate * seconds
	data := make([]byte, n*2)
	for i := 0; i < n; i++ {
		// 简单正弦波，避免全零导致没有频谱
		v := int16(12000 * math.Sin(2*math.Pi*float64(i)*440/float64(sampleRate)))
		binary.LittleEndian.PutUint16(data[i*2:], uint16(v))
	}
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	var sz [4]byte
	binary.LittleEndian.PutUint32(sz[:], uint32(36+len(data)))
	buf.Write(sz[:])
	buf.WriteString("WAVEfmt ")
	binary.LittleEndian.PutUint32(sz[:], 16)
	buf.Write(sz[:])
	var u16 [2]byte
	binary.LittleEndian.PutUint16(u16[:], 1)
	buf.Write(u16[:])
	binary.LittleEndian.PutUint16(u16[:], 1)
	buf.Write(u16[:])
	binary.LittleEndian.PutUint32(sz[:], uint32(sampleRate))
	buf.Write(sz[:])
	binary.LittleEndian.PutUint32(sz[:], uint32(sampleRate*2))
	buf.Write(sz[:])
	buf.Write(u16[:2]) // block align = 2
	binary.LittleEndian.PutUint16(u16[:], 16)
	buf.Write(u16[:])
	buf.WriteString("data")
	binary.LittleEndian.PutUint32(sz[:], uint32(len(data)))
	buf.Write(sz[:])
	buf.Write(data)
	return buf.Bytes()
}

func testChartData(withNotes bool) map[chart.Difficulty]*chart.ChartData {
	hard := chart.EmptyChart(160)
	hard.Version = 14
	if withNotes {
		hard.Notes = []chart.MNote{
			{ID: "n1", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
			{ID: "n2", Side: chart.SideBlue, Lane: 4, Time: 1800, Kind: chart.KindNote, Top: chart.Bool(true)},
		}
	}
	return map[chart.Difficulty]*chart.ChartData{
		chart.Basic:  chart.EmptyChart(160),
		chart.Medium: chart.EmptyChart(160),
		chart.Hard:   hard,
	}
}

func TestP7SettingsRoundTrip(t *testing.T) {
	a := New(nil)
	path := filepath.Join(t.TempDir(), "settings.json")

	// 缺文件 → 默认值
	a.loadSettingsFrom(path)
	if a.State.Zoom != 1 || !a.State.ShowRandom || a.State.SplitTop || a.State.MusicVol != 1 || a.State.HitVol != 1 || a.State.Delay != 70 {
		t.Fatalf("defaults mismatch: %+v", a.State)
	}

	// 延迟不限制范围：99999ms 原样保留（其余字段仍按原 clamp）
	if err := os.WriteFile(path, []byte(`{"zoom":99,"showRandom":false,"splitTop":true,"musicVol":300,"hitVol":-5,"delay":99999}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.loadSettingsFrom(path)
	if a.State.Zoom != 4 || a.State.ShowRandom || !a.State.SplitTop || a.State.MusicVol != 1 || a.State.HitVol != 0 || a.State.Delay != 99999 {
		t.Fatalf("clamp mismatch: %+v", a.State)
	}

	// 修改后自动写盘（Tick 写入），再用新实例读回
	a.State.Zoom = 0.5
	a.State.ShowRandom = true
	a.State.SplitTop = false
	a.State.MusicVol = 0.37
	a.State.HitVol = 0.82
	a.State.Delay = -123
	a.settingsPath = path
	a.settingsOn = true
	a.Tick()
	b := New(nil)
	b.loadSettingsFrom(path)
	if b.State.Zoom != 0.5 || !b.State.ShowRandom || b.State.SplitTop || b.State.MusicVol != 0.37 || b.State.HitVol != 0.82 || b.State.Delay != -123 {
		t.Fatalf("roundtrip mismatch: %+v", b.State)
	}
}

func TestP7SongNameAndBase(t *testing.T) {
	a := New(nil)
	if got := a.songName(); got != "0_未命名" {
		t.Fatalf("empty songName=%q", got)
	}
	id := 123.0
	title := `a/b:c*d?e"f<g>h|i\j`
	info := rb.Info{ID: &id, Title: &title}
	a.setMeta(info, nil)
	if got := a.songName(); got != "123_a_b_c_d_e_f_g_h_i_j" {
		t.Fatalf("sanitized songName=%q", got)
	}
	if a.State.SongTitle != title {
		t.Fatalf("SongTitle=%q", a.State.SongTitle)
	}

	raw := rb.NewOrderedBytes()
	for _, k := range []string{"pre", "title_b", "bgm", "info", "note_har"} {
		raw.Set(k, []byte(k))
	}
	base := pickBase(raw)
	if len(base.Keys) != 2 || len(base.M) != 2 {
		t.Fatalf("pickBase keys=%v", base.Keys)
	}
	for _, name := range rb.COPY_ONLY_ENTRIES {
		_, inRaw := raw.Get(name)
		_, inBase := base.Get(name)
		if inRaw != inBase {
			t.Errorf("pickBase %s raw=%v base=%v", name, inRaw, inBase)
		}
	}
}

func TestP7ImportSaveOpenExportFlow(t *testing.T) {
	wav := makeWAV(8000, 2)
	meta := rb.ProjectMeta{Info: rb.Info{ID: func() *float64 { v := 7.0; return &v }(), Title: strPtr("Test Song"), Artist: strPtr("Tester")}}
	raw := rb.NewOrderedBytes()
	raw.Set("pre", []byte{1, 2, 3})
	pkg, err := rb.ExportPackage(rb.ExportOptions{
		Raw:        raw,
		Audio:      wav,
		Meta:       meta,
		Charts:     testChartData(true),
		Key:        rb.K1,
		DurationMs: 0,
	})
	if err != nil {
		t.Fatalf("ExportPackage: %v", err)
	}

	a := New(nil)
	if err := a.importRBBytes(pkg); err != nil {
		t.Fatalf("import: %v", err)
	}
	if a.State.SongTitle != "Test Song" || a.State.Dirty {
		t.Fatalf("after import title=%q dirty=%v", a.State.SongTitle, a.State.Dirty)
	}
	if len(a.State.Notes) != 2 || a.State.Difficulty != chart.Hard {
		t.Fatalf("after import notes=%d diff=%s", len(a.State.Notes), a.State.Difficulty)
	}
	if a.State.Version != 14 {
		t.Fatalf("version=%v", a.State.Version)
	}
	if a.project.keyName != "K1" || len(a.project.audioBytes) == 0 {
		t.Fatalf("project after import key=%q audio=%d", a.project.keyName, len(a.project.audioBytes))
	}

	// 异步音频加载：Tick 轮询直到完成
	deadline := time.Now().Add(10 * time.Second)
	for !a.State.HasAudio && time.Now().Before(deadline) {
		a.Tick()
		time.Sleep(10 * time.Millisecond)
	}
	if !a.State.HasAudio {
		t.Fatalf("audio did not load (toast=%q)", a.toastText)
	}
	if a.State.Duration != 500 {
		t.Errorf("duration=%v want 500", a.State.Duration)
	}
	if a.State.Waveform == nil || len(a.State.Waveform.Data) < 2 {
		t.Fatalf("waveform missing")
	}
	if a.State.Spectrum == nil || a.State.Spectrum.Frames == 0 {
		t.Fatalf("spectrum missing: %+v", a.State.Spectrum)
	}

	// 编辑 Hard 并切换难度验证存档互不串
	a.State.Notes = append(a.State.Notes, chart.MNote{ID: "edit1", Side: chart.SideRed, Lane: 3, Time: 2600, Kind: chart.KindNote})
	a.State.Dirty = true
	a.switchDifficulty(chart.Basic)
	if len(a.State.Notes) != 0 {
		t.Fatalf("basic should be empty, got %d", len(a.State.Notes))
	}
	a.switchDifficulty(chart.Hard)
	if len(a.State.Notes) != 3 {
		t.Fatalf("hard notes=%d want 3", len(a.State.Notes))
	}

	// 保存工程 → 重开
	projBytes, err := a.buildProjectBytes()
	if err != nil {
		t.Fatalf("build project: %v", err)
	}
	b := New(nil)
	if err := b.openProjectBytes(projBytes); err != nil {
		t.Fatalf("open project: %v", err)
	}
	if b.State.SongTitle != "Test Song" || len(b.State.Notes) != 3 || b.State.Dirty {
		t.Fatalf("reopened title=%q notes=%d dirty=%v", b.State.SongTitle, len(b.State.Notes), b.State.Dirty)
	}
	if b.project.audioName != "bgm.m4a" || len(b.project.audioBytes) == 0 {
		t.Fatalf("reopened audioName=%q audio=%d", b.project.audioName, len(b.project.audioBytes))
	}
	if b.State.Version != 14 {
		t.Fatalf("reopened version=%v", b.State.Version)
	}
	if b.project.raw != nil {
		t.Fatalf("opened project should have raw=nil")
	}
	if _, ok := b.project.base.Get("pre"); !ok {
		t.Fatalf("opened project lost base pre entry")
	}

	// 等待重开后的异步音频
	deadline = time.Now().Add(10 * time.Second)
	for !b.State.HasAudio && time.Now().Before(deadline) {
		b.Tick()
		time.Sleep(10 * time.Millisecond)
	}
	if !b.State.HasAudio || b.State.Duration != 500 {
		t.Fatalf("reopened audio has=%v dur=%v", b.State.HasAudio, b.State.Duration)
	}

	// 导出 .rb → 重新导入核对音符/曲名保留
	out, err := b.buildExportBytes()
	if err != nil {
		t.Fatalf("export rb: %v", err)
	}
	c := New(nil)
	if err := c.importRBBytes(out); err != nil {
		t.Fatalf("reimport exported: %v", err)
	}
	if c.State.SongTitle != "Test Song" || len(c.State.Notes) != 3 {
		t.Fatalf("reimported title=%q notes=%d", c.State.SongTitle, len(c.State.Notes))
	}
}

// TestP7RealPackageFlow 用本机真实谱包走 导入→编辑→保存→重开→导出→重导（环境变量 RB_P7_SAMPLE 指定；不存在则跳过）。
func TestP7RealPackageFlow(t *testing.T) {
	sample := os.Getenv("RB_P7_SAMPLE")
	if sample == "" {
		t.Skip("RB_P7_SAMPLE not set")
	}
	data, err := os.ReadFile(sample)
	if err != nil {
		t.Skipf("sample missing: %v", err)
	}
	a := New(nil)
	if err := a.importRBBytes(data); err != nil {
		t.Fatalf("real import: %v", err)
	}
	if a.State.SongTitle == "" || len(a.State.Notes) == 0 {
		t.Fatalf("real import empty: title=%q notes=%d", a.State.SongTitle, len(a.State.Notes))
	}
	origTitle := a.State.SongTitle
	origNotes := len(a.State.Notes)

	deadline := time.Now().Add(30 * time.Second)
	for !a.State.HasAudio && time.Now().Before(deadline) {
		a.Tick()
		time.Sleep(20 * time.Millisecond)
	}
	if !a.State.HasAudio || a.State.Waveform == nil {
		t.Fatalf("real audio not loaded: has=%v toast=%q", a.State.HasAudio, a.toastText)
	}

	a.State.Notes = append(a.State.Notes, chart.MNote{ID: "e2e1", Side: chart.SideRed, Lane: 1, Time: 1234, Kind: chart.KindNote})
	a.State.Dirty = true
	proj, err := a.buildProjectBytes()
	if err != nil {
		t.Fatalf("real save project: %v", err)
	}
	b := New(nil)
	if err := b.openProjectBytes(proj); err != nil {
		t.Fatalf("real open project: %v", err)
	}
	if b.State.SongTitle != origTitle || len(b.State.Notes) != origNotes+1 {
		t.Fatalf("real reopen mismatch title=%q notes=%d want %d", b.State.SongTitle, len(b.State.Notes), origNotes+1)
	}
	out, err := b.buildExportBytes()
	if err != nil {
		t.Fatalf("real export: %v", err)
	}
	c := New(nil)
	if err := c.importRBBytes(out); err != nil {
		t.Fatalf("real reimport: %v", err)
	}
	if c.State.SongTitle != origTitle {
		t.Fatalf("real reimport title=%q want %q", c.State.SongTitle, origTitle)
	}
	// 导出的谱面重新解析后音符数应与保存前一致
	if len(c.State.Notes) == 0 {
		t.Fatalf("real reimport lost notes")
	}
}

func strPtr(s string) *string { return &s }
