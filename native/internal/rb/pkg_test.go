package rb

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"reflect"
	"testing"

	"rbeditor/internal/chart"
)

func TestResizeCover(t *testing.T) {
	// 40×20 源图：左半红、右半蓝，中心裁出 20×20（左 10 列红、右 10 列蓝）
	src := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			if x < 20 {
				src.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{0, 0, 255, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{16, 8, 32} {
		out := ResizeCover(buf.Bytes(), size)
		if out == nil {
			t.Fatalf("size %d: nil output", size)
		}
		img, err := png.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatalf("size %d: decode output: %v", size, err)
		}
		if img.Bounds().Dx() != size || img.Bounds().Dy() != size {
			t.Fatalf("size %d: got bounds %v", size, img.Bounds())
		}
		// 中心裁剪后左红右蓝（左侧采样应为纯红，右侧纯蓝）
		r, g, b, a := img.At(size/4, size/2).RGBA()
		if r>>8 < 250 || g>>8 > 5 || b>>8 > 5 || a>>8 < 250 {
			t.Fatalf("size %d: left quarter pixel = %d,%d,%d,%d", size, r>>8, g>>8, b>>8, a>>8)
		}
		r, g, b, _ = img.At(size*3/4, size/2).RGBA()
		if b>>8 < 250 || r>>8 > 5 || g>>8 > 5 {
			t.Fatalf("size %d: right quarter pixel = %d,%d,%d", size, r>>8, g>>8, b>>8)
		}
	}
	if ResizeCover([]byte("not an image"), 16) != nil {
		t.Fatal("invalid image should return nil")
	}
	if ResizeCover(buf.Bytes(), 0) != nil {
		t.Fatal("size 0 should return nil")
	}
	if ResizeCover(nil, 16) != nil {
		t.Fatal("nil bytes should return nil")
	}
}

func TestResizeCoverAlpha(t *testing.T) {
	// 4×4 全透明，中心 2×2 半透明绿：缩放不能发黑（NRGBA 保真）
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 1; y < 3; y++ {
		for x := 1; x < 3; x++ {
			src.SetNRGBA(x, y, color.NRGBA{0, 255, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	out := ResizeCover(buf.Bytes(), 4)
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, a := img.At(0, 0).RGBA()
	if a != 0 || r != 0 || g != 0 || b != 0 {
		t.Fatalf("corner should stay transparent black, got %d,%d,%d,%d", r>>8, g>>8, b>>8, a>>8)
	}
	_, g, _, a = img.At(2, 2).RGBA()
	if a>>8 < 240 || g>>8 < 240 {
		t.Fatalf("center should stay green, got g=%d a=%d", g>>8, a>>8)
	}
}

func TestParseInfoRoundTrip(t *testing.T) {
	in := Info{
		ID:          floatPtr(999100066),
		Title:       strp("魔理沙test"),
		TitleHira:   strp("まりさと"),
		TitleRoman:  strp("Marisa"),
		Artist:      strp("ARM(IOSYS)&<x>"),
		ArtistHira:  strp(""),
		ArtistRoman: strp("ROM"),
		BpmMin:      floatPtr(170),
		BpmMax:      floatPtr(180),
		Levels:      &Levels{Basic: 5, Medium: 9, Hard: 11},
	}
	xmlBytes := BuildInfoXml(in)
	// 带 BOM（LoadRbPackage 的真实路径）
	got := ParseInfo(string(xmlBytes))
	if !reflect.DeepEqual(got, in) {
		t.Errorf("ParseInfo(BOM) mismatch:\n got %+v\nwant %+v", got, in)
	}
	// 不带 BOM 的纯 XML
	got2 := ParseInfo(string(xmlBytes[3:]))
	if !reflect.DeepEqual(got2, in) {
		t.Errorf("ParseInfo(no BOM) mismatch:\n got %+v\nwant %+v", got2, in)
	}
	// 缺字段：levels 补 0，字符串字段为空串，数字字段 nil
	empty := ParseInfo(`<?xml version="1.0"?><plist version="1.0"><dict><key>BpmMin</key><integer>abc</integer><key>MusicName</key><string>hi &amp; bye</string></dict></plist>`)
	if empty.Title == nil || *empty.Title != "hi & bye" {
		t.Errorf("title=%v", empty.Title)
	}
	if empty.BpmMin == nil || !math.IsNaN(*empty.BpmMin) {
		t.Errorf("bpmMin=%v", empty.BpmMin)
	}
	if empty.Levels == nil || *empty.Levels != (Levels{}) {
		t.Errorf("levels=%v", empty.Levels)
	}
	// 无 plist dict
	none := ParseInfo(`<html/>`)
	if none.Title != nil || none.ID != nil {
		t.Errorf("none=%+v", none)
	}
}

func TestLoadRbPackageRoundTrip(t *testing.T) {
	charts := map[chart.Difficulty]*chart.ChartData{}
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	charts[chart.Basic].Notes = []chart.MNote{note(func(n *chart.MNote) { n.ID = "x"; n.Lane = 0; n.Time = 500 })}
	charts[chart.Hard].Notes = []chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 2; n.Time = 1000 }),
		note(func(n *chart.MNote) { n.ID = "b"; n.Side = chart.SideBlue; n.Lane = 4; n.Time = 1300 }),
	}
	charts[chart.Hard].BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 120}, {Time: 1000, Bpm: 200}}
	info := oracleMetaInfo()
	exp, err := ExportPackage(ExportOptions{
		Raw:        NewOrderedBytes(),
		Audio:      []byte{9, 8, 7, 6},
		Meta:       ProjectMeta{Info: info},
		Charts:     charts,
		Key:        K2,
		DurationMs: 30000,
	})
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := LoadRbPackage(exp)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.KeyName != "K2" {
		t.Errorf("keyName=%s", pkg.KeyName)
	}
	if !bytes.Equal(pkg.Bgm, []byte{9, 8, 7, 6}) {
		t.Errorf("bgm=%v", pkg.Bgm)
	}
	if len(pkg.Charts) != 2 || pkg.Charts[chart.Basic] == nil || pkg.Charts[chart.Hard] == nil || pkg.Charts[chart.Medium] != nil {
		t.Errorf("charts=%v", pkg.Charts)
	}
	if pkg.Charts[chart.Hard] != nil && len(pkg.Charts[chart.Hard].Notes) != 2 {
		t.Errorf("hard notes=%d", len(pkg.Charts[chart.Hard].Notes))
	}
	if pkg.Info.Title == nil || *pkg.Info.Title != *info.Title {
		t.Errorf("title=%v", pkg.Info.Title)
	}
	if pkg.Info.BpmMin == nil || *pkg.Info.BpmMin != 120 || pkg.Info.BpmMax == nil || *pkg.Info.BpmMax != 200 {
		t.Errorf("bpm min/max=%v %v", pkg.Info.BpmMin, pkg.Info.BpmMax)
	}
	if pkg.Info.Levels == nil || *pkg.Info.Levels != *info.Levels {
		t.Errorf("levels=%v", pkg.Info.Levels)
	}
	// raw 保留加密原条目
	if blob, ok := pkg.Raw.Get("info"); !ok || bytes.Equal(blob, BuildInfoXml(info)) {
		t.Errorf("raw info should be encrypted original")
	}
	if _, err := LoadRbPackage([]byte("not a zip")); err == nil {
		t.Error("bad zip should fail")
	}
	// 无任何 note 条目 → 匹配不到 key
	noChart := NewOrderedBytes()
	noChart.Set("info", EncryptEntry(BuildInfoXml(info), K1))
	if _, err := LoadRbPackage(ZipStore(noChart)); err == nil {
		t.Error("package without charts should fail key detection")
	}
}