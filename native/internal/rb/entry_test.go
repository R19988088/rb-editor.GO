package rb

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"rbeditor/internal/chart"
)

// makePlainPack 造一个“明文包”：条目不加密，直接把 RBFF / plist / 音频写进 zip。
func makePlainPack(t *testing.T) []byte {
	t.Helper()
	base := chart.EmptyChart(150)
	base.Notes = []chart.MNote{
		{ID: "a", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "b", Side: chart.SideBlue, Lane: 4, Time: 1400, Kind: chart.KindLong, LongTime: chart.Num(300)},
	}
	rbff, err := EncodeRbff(base, 30000)
	if err != nil {
		t.Fatal(err)
	}
	info := Info{
		ID:     floatPtr(803200021),
		Title:  strp("明文包测试"),
		Artist: strp("RBHOT Style"),
		Levels: &Levels{Basic: 3, Medium: 6, Hard: 9},
	}
	entries := NewOrderedBytes()
	entries.Set("info", BuildInfoXml(info))
	entries.Set("note_bas", rbff)
	entries.Set("note_med", rbff)
	entries.Set("note_har", rbff)
	entries.Set("bgm", []byte("ID3\x03\x00\x00\x00fake-mp3-body"))
	entries.Set("artwork", bytes.Repeat([]byte{0x89, 'P', 'N', 'G'}, 4))
	return ZipStore(entries)
}

func TestPlainPackageLoad(t *testing.T) {
	data := makePlainPack(t)
	pkg, err := LoadRbPackage(data)
	if err != nil {
		t.Fatalf("load plain: %v", err)
	}
	if pkg.KeyName != "" || !pkg.Plain {
		t.Fatalf("plain flag: key=%q plain=%v", pkg.KeyName, pkg.Plain)
	}
	if got := pkg.Info.TitleStr(); got != "明文包测试" {
		t.Fatalf("title=%q", got)
	}
	hard := pkg.Charts[chart.Hard]
	if hard == nil || len(hard.Notes) != 2 {
		t.Fatalf("hard chart notes=%v", hard)
	}
	if !bytes.HasPrefix(pkg.Bgm, []byte("ID3")) {
		t.Fatalf("bgm=%v", pkg.Bgm[:4])
	}
	if !LooksLikePlainEntry(pkg.Cover) {
		t.Fatalf("cover should look plain: %v", pkg.Cover[:4])
	}
}

func TestPlainPackageExportKeepsPlain(t *testing.T) {
	data := makePlainPack(t)
	pkg, err := LoadRbPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	charts := map[chart.Difficulty]*chart.ChartData{}
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	charts[chart.Hard] = chartFromTest(pkg, chart.Hard)
	out, err := ExportPackage(ExportOptions{
		Raw:        pkg.Raw,
		Audio:      pkg.Bgm,
		Meta:       ProjectMeta{Info: pkg.Info, Cover: pkg.Cover},
		Charts:     charts,
		Key:        nil, // 明文包导出不加密
		DurationMs: 30000,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Unzip(out)
	if err != nil {
		t.Fatal(err)
	}
	noteBlob, ok := raw.Get("note_har")
	if !ok {
		t.Fatal("exported note_har missing")
	}
	if !isRbff(noteBlob) {
		t.Fatalf("exported note_har should stay plaintext, head=%x", noteBlob[:8])
	}
	again, err := LoadRbPackage(out)
	if err != nil {
		t.Fatalf("reload exported plain: %v", err)
	}
	if !again.Plain || again.Info.TitleStr() != "明文包测试" {
		t.Fatalf("reloaded plain=%v title=%q", again.Plain, again.Info.TitleStr())
	}
	if got := len(again.Charts[chart.Hard].Notes); got != 2 {
		t.Fatalf("reloaded notes=%d", got)
	}
}

// chartFromTest 把解析出的 RBFF 谱面转回编辑器模型（只用于导出测试）。
func chartFromTest(pkg *RbPackage, d chart.Difficulty) *chart.ChartData {
	c := chart.EmptyChart(150)
	c.Notes = ChartToNotes(pkg.Charts[d], 7)
	c.Chains = ChartChains(pkg.Charts[d])
	c.Links = ChartLinks(pkg.Charts[d])
	bpms := make([]chart.BpmEvent, 0, len(pkg.Charts[d].Bpms))
	for _, b := range pkg.Charts[d].Bpms {
		bpms = append(bpms, chart.BpmEvent{Time: float64(b.Time), Bpm: b.Bpm})
	}
	c.BpmEvents = chart.BpmEventsFromChart(pkg.Charts[d].Bpm, bpms)
	return c
}

func TestRbhotContainerRejected(t *testing.T) {
	entries := NewOrderedBytes()
	entries.Set("info", []byte("=RBHOT=\x8aC\x00B\x86R0lGODlhAQABAAAAACw="))
	entries.Set("note_bas", []byte("=RBHOT=\x8aC\x01B\x86R0lGODlhAQABAAAAACw="))
	data := ZipStore(entries)
	_, err := LoadRbPackage(data)
	if !errors.Is(err, ErrRbhotEncrypted) {
		t.Fatalf("want ErrRbhotEncrypted, got %v", err)
	}
	if !IsRbhotContainer(entries.M["info"]) {
		t.Fatal("IsRbhotContainer should detect =RBHOT= header")
	}
}

func TestUnknownKeyMessage(t *testing.T) {
	entries := NewOrderedBytes()
	entries.Set("note_bas", bytes.Repeat([]byte{0x11}, 64))
	_, err := LoadRbPackage(ZipStore(entries))
	if err == nil || err.Error() == "" {
		t.Fatalf("want key error, got %v", err)
	}
}

// TestPlainRealPackage 用本机真实明文谱包验证（环境变量 RB_PLAIN_SAMPLE 指定）。
func TestPlainRealPackage(t *testing.T) {
	path := os.Getenv("RB_PLAIN_SAMPLE")
	if path == "" {
		t.Skip("RB_PLAIN_SAMPLE not set")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("sample missing: %v", err)
	}
	pkg, err := LoadRbPackage(data)
	if err != nil {
		t.Fatalf("real plain import: %v", err)
	}
	if !pkg.Plain {
		t.Fatalf("expected plain package, key=%q", pkg.KeyName)
	}
	if pkg.Info.TitleStr() == "" {
		t.Fatalf("empty title")
	}
	total := 0
	for _, d := range chart.DIFFS {
		if c := pkg.Charts[d]; c != nil {
			total += len(c.Notes)
		}
	}
	if total == 0 {
		t.Fatalf("no notes parsed")
	}
	if len(pkg.Bgm) == 0 {
		t.Fatalf("no bgm")
	}
	t.Logf("title=%q notes=%d bgm=%d bytes key=%q", pkg.Info.TitleStr(), total, len(pkg.Bgm), pkg.KeyName)
}
