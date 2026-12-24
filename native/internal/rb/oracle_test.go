package rb

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"rbeditor/internal/chart"
)

type oracleFile map[string]json.RawMessage

func loadOracle(t *testing.T) oracleFile {
	t.Helper()
	data, err := os.ReadFile("../../parity/p2/fixtures/oracle.json")
	if err != nil {
		t.Skipf("oracle fixture missing (run TS oracle first): %v", err)
	}
	var o oracleFile
	if err := json.Unmarshal(data, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func (o oracleFile) raw(t *testing.T, key string) json.RawMessage {
	t.Helper()
	r, ok := o[key]
	if !ok {
		t.Fatalf("oracle key %q missing", key)
	}
	return r
}

func (o oracleFile) hexBytes(t *testing.T, key string) []byte {
	t.Helper()
	var s string
	if err := json.Unmarshal(o.raw(t, key), &s); err != nil {
		t.Fatal(err)
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// checkTS 把 TS oracle 的 JSON 解成同一 Go 类型后与 Go 实现结果做深比较。
func checkTS(t *testing.T, name string, tsRaw json.RawMessage, newDst func() any, goVal any) {
	t.Helper()
	dst := newDst()
	if err := json.Unmarshal(tsRaw, dst); err != nil {
		t.Fatalf("%s: decode TS: %v", name, err)
	}
	got := reflect.ValueOf(dst).Elem().Interface()
	if !reflect.DeepEqual(got, goVal) {
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(goVal)
		t.Errorf("%s: mismatch\n  TS(decoded): %s\n  Go         : %s", name, truncateJSON(a, 3000), truncateJSON(b, 3000))
	}
}

func truncateJSON(b []byte, n int) string {
	s := string(b)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func oracleCharts() map[chart.Difficulty]*chart.ChartData {
	basic := chart.EmptyChart(150)
	basic.Notes = []chart.MNote{{ID: "x", Side: chart.SideRed, Lane: 0, Time: 500, Kind: chart.KindNote}}
	basic.BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 120}, {Time: 1000, Bpm: 200}}

	medium := chart.EmptyChart(180)

	hard := chart.EmptyChart(160)
	hard.Notes = []chart.MNote{
		{ID: "a", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "b", Side: chart.SideBlue, Lane: 4, Time: 1300, Kind: chart.KindNote, Top: chart.Bool(true), Fly: chart.Num(1800)},
		{ID: "c", Side: chart.SideRed, Lane: 1, Time: 2000, Kind: chart.KindLong, LongTime: chart.Num(900), Vo: chart.Bool(true), Plain: chart.Bool(true)},
		{ID: "d", Side: chart.SideBlue, Lane: 3, Time: 3000, Kind: chart.KindSlide,
			SlidePath: []chart.SlidePoint{{Lane: 3, Time: 3000}, {Lane: 5, Time: 3200}, {Lane: 2, Time: 3400}},
			SlideTo:   &chart.SlidePoint{Lane: 2, Time: 3400}},
		{ID: "e", Side: chart.SideRed, Lane: 6, Time: 4000, Kind: chart.KindNote, Random: chart.Bool(true), Vo: chart.Bool(true), Raw: &chart.NoteRaw{SameTimeReflects: 5, ExtraFlags: 0x42}, Sim: chart.Bool(true)},
		{ID: "f", Side: chart.SideBlue, Lane: 0, Time: 5000, Kind: chart.KindNote, Fly: chart.Num(3000)},
	}
	hard.Chains = [][]string{{"a", "b"}, {"d", "f"}}
	hard.BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 160}, {Time: 2500, Bpm: 120}, {Time: 5000, Bpm: 0.5}}
	hard.Links = []chart.Link{{From: "a", To: "b"}, {From: "c", To: "d"}}
	hard.Version = 14
	return map[chart.Difficulty]*chart.ChartData{chart.Basic: basic, chart.Medium: medium, chart.Hard: hard}
}

func strp(s string) *string { return &s }

// normalizeZipTimes 把 zip 里本地头/中央目录的 DOS 时间日期字段清零，便于逐字节比较（时间戳天然随当前时间变化）。
func normalizeZipTimes(b []byte) []byte {
	out := append([]byte(nil), b...)
	off := 0
	for off+4 <= len(out) {
		sig := binary.LittleEndian.Uint32(out[off:])
		switch sig {
		case 0x04034b50:
			if off+30 > len(out) {
				return out
			}
			for i := 10; i < 14; i++ {
				out[off+i] = 0
			}
			// CRC 随 project.json 键序变化，清零后比较结构
			for i := 14; i < 18; i++ {
				out[off+i] = 0
			}
			nameLen := int(binary.LittleEndian.Uint16(out[off+26:]))
			extraLen := int(binary.LittleEndian.Uint16(out[off+28:]))
			compSize := int(binary.LittleEndian.Uint32(out[off+18:]))
			off += 30 + nameLen + extraLen + compSize
		case 0x02014b50:
			if off+46 > len(out) {
				return out
			}
			for i := 12; i < 16; i++ {
				out[off+i] = 0
			}
			for i := 16; i < 20; i++ {
				out[off+i] = 0
			}
			nameLen := int(binary.LittleEndian.Uint16(out[off+28:]))
			extraLen := int(binary.LittleEndian.Uint16(out[off+30:]))
			commentLen := int(binary.LittleEndian.Uint16(out[off+32:]))
			off += 46 + nameLen + extraLen + commentLen
		case 0x06054b50:
			return out
		default:
			return out
		}
	}
	return out
}

// maskZipEntry 返回副本，把指定条目的数据区清零（用于比对除该条目载荷之外的 zip 结构）。
func maskZipEntry(b []byte, name string) []byte {
	out := append([]byte(nil), b...)
	off := 0
	for off+30 <= len(out) && binary.LittleEndian.Uint32(out[off:]) == 0x04034b50 {
		nameLen := int(binary.LittleEndian.Uint16(out[off+26:]))
		extraLen := int(binary.LittleEndian.Uint16(out[off+28:]))
		compSize := int(binary.LittleEndian.Uint32(out[off+18:]))
		entry := string(out[off+30 : off+30+nameLen])
		start := off + 30 + nameLen + extraLen
		if entry == name {
			for i := start; i < start+compSize && i < len(out); i++ {
				out[i] = 0
			}
		}
		off = start + compSize
	}
	return out
}

func hexDiff(a, b []byte) string {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			lo := i - 16
			if lo < 0 {
				lo = 0
			}
			hiA := i + 32
			if hiA > len(a) {
				hiA = len(a)
			}
			hiB := i + 32
			if hiB > len(b) {
				hiB = len(b)
			}
			return fmt.Sprintf("first diff at byte %d (len A=%d B=%d)\n  A: %s\n  B: %s", i, len(a), len(b), hex.EncodeToString(a[lo:hiA]), hex.EncodeToString(b[lo:hiB]))
		}
	}
	return fmt.Sprintf("common prefix equal, len A=%d B=%d", len(a), len(b))
}

func TestOracleBlowfish(t *testing.T) {
	o := loadOracle(t)
	var plains map[string]string
	if err := json.Unmarshal(o.raw(t, "blowfish"), &plains); err != nil {
		t.Fatal(err)
	}
	for key, wantHex := range plains {
		parts := strings.Split(key, "_")
		var ln int
		fmt.Sscanf(parts[1], "%d", &ln)
		plain := make([]byte, ln)
		for i := range plain {
			plain[i] = byte((i*37 + 11) & 0xff)
		}
		k := K1
		if parts[0] == "k2" {
			k = K2
		}
		got := hex.EncodeToString(EncryptEntry(plain, k))
		if got != wantHex {
			t.Errorf("%s mismatch\n TS %s\n Go %s", key, wantHex, got)
		}
	}
}

func TestOracleInfoXml(t *testing.T) {
	o := loadOracle(t)
	level := &Levels{Basic: 5, Medium: 9, Hard: 11}
	info := Info{
		ID:          floatPtr(999100066),
		Title:       strp("魔理沙test"),
		TitleHira:   strp("まりさと"),
		TitleRoman:  strp("Marisa"),
		Artist:      strp("ARM(IOSYS)&<x>"),
		ArtistHira:  strp(""),
		ArtistRoman: strp("ROM"),
		BpmMin:      floatPtr(170),
		BpmMax:      floatPtr(180),
		Levels:      level,
	}
	got := BuildInfoXml(info)
	want := o.hexBytes(t, "infoXml")
	if !bytes.Equal(got, want) {
		t.Errorf("infoXml mismatch: %s", hexDiff(got, want))
	}
}

func TestOracleRbff(t *testing.T) {
	o := loadOracle(t)
	charts := oracleCharts()
	raw, err := EncodeRbff(charts[chart.Hard], 8000)
	if err != nil {
		t.Fatal(err)
	}
	want := o.hexBytes(t, "rbffHard")
	if !bytes.Equal(raw, want) {
		t.Fatalf("rbffHard mismatch: %s", hexDiff(raw, want))
	}
	back, err := ParseRbff(raw)
	if err != nil {
		t.Fatal(err)
	}
	checkTS(t, "parsedHard", o.raw(t, "parsedHard"), func() any { return &RbChart{} }, *back)
	checkTS(t, "chainsHard", o.raw(t, "chainsHard"), func() any { return &[][]string{} }, ChartChains(back))
	checkTS(t, "linksHard", o.raw(t, "linksHard"), func() any { return &[]chart.Link{} }, ChartLinks(back))
	notes7 := ChartToNotes(back, 7)
	checkTS(t, "notesFromHard", o.raw(t, "notesFromHard"), func() any { return &[]chart.MNote{} }, notes7)
	checkTS(t, "simNotes", o.raw(t, "simNotes"), func() any { return &[]chart.MNote{} }, MarkSim(notes7))
}

func TestOracleRandom(t *testing.T) {
	o := loadOracle(t)
	var rnotes []chart.MNote
	for i := 0; i < 30; i++ {
		side := chart.SideRed
		if i%3 == 0 {
			side = chart.SideBlue
		}
		n := chart.MNote{
			ID:     "r" + itoa(i),
			Side:   side,
			Lane:   0,
			Time:   float64(1000 + (i%10)*250),
			Kind:   chart.KindNote,
			Random: chart.Bool(true),
			Vo:     chart.Bool(true),
		}
		if i >= 10 {
			n.Time += 50
		}
		if i%7 == 0 {
			n.Kind = chart.KindLong
			n.LongTime = chart.Num(600)
		}
		rnotes = append(rnotes, n)
	}
	rnotes = append(rnotes, chart.MNote{ID: "fx", Side: chart.SideRed, Lane: 3, Time: 1200, Kind: chart.KindNote})
	cases := []struct {
		key    string
		seed   int
		chains [][]string
	}{
		{"random42", 42, [][]string{{"r1", "r2", "r3"}}},
		{"random7", 7, [][]string{}},
		{"random0", 0, [][]string{{"r5", "r6"}}},
	}
	for _, tc := range cases {
		got := AssignRandomLanes(rnotes, tc.seed, tc.chains)
		checkTS(t, tc.key, o.raw(t, tc.key), func() any { return &[]chart.MNote{} }, got)
	}
}

func oracleMetaInfo() Info {
	return Info{
		ID:          floatPtr(100000101),
		Title:       strp("曲名A&B"),
		TitleHira:   strp("ひらがな"),
		TitleRoman:  strp("Kyoku"),
		Artist:      strp("Artist"),
		ArtistHira:  strp("あーてぃすと"),
		ArtistRoman: strp("ArtistRoman"),
		BpmMin:      floatPtr(120),
		BpmMax:      floatPtr(200),
		Levels:      &Levels{Basic: 1, Medium: 5, Hard: 10},
	}
}

func TestOracleProjectFile(t *testing.T) {
	o := loadOracle(t)
	charts := oracleCharts()
	meta := ProjectMeta{Info: oracleMetaInfo(), Cover: []byte{9, 9, 9}}
	base := NewOrderedBytes()
	base.Set("pre", []byte{1, 2, 3})
	base.Set("title_b", []byte{4, 5})
	proj, err := SaveProjectFile(meta, charts, []byte{7, 7}, strp("bgm.m4a"), base, "K2")
	if err != nil {
		t.Fatal(err)
	}
	tsZip := o.hexBytes(t, "projZip")

	// project.json 逐字符一致
	tsFiles, err := Unzip(tsZip)
	if err != nil {
		t.Fatal(err)
	}
	goFiles, err := Unzip(proj)
	if err != nil {
		t.Fatal(err)
	}
	// project.json：长度一致 + 语义一致（MNote 键序由 JS 对象插入顺序决定，上游本身不固定，不要求字节级键序）
	var tsJSON string
	json.Unmarshal(o.raw(t, "projJson"), &tsJSON)
	goJSON := goFiles.M["project.json"]
	if len(goJSON) != len(tsJSON) {
		t.Errorf("project.json length mismatch: TS %d Go %d", len(tsJSON), len(goJSON))
	}
	var tsAny, goAny any
	if err := json.Unmarshal([]byte(tsJSON), &tsAny); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(goJSON, &goAny); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tsAny, goAny) {
		t.Errorf("project.json semantic mismatch\n TS: %s\n Go: %s", tsJSON, goJSON)
	}
	var tsKeys []string
	json.Unmarshal(o.raw(t, "projKeys"), &tsKeys)
	if !reflect.DeepEqual(goFiles.Keys, tsKeys) {
		t.Errorf("zip entry order mismatch: TS %v Go %v", tsKeys, goFiles.Keys)
	}
	if !reflect.DeepEqual(tsFiles.Keys, tsKeys) {
		t.Errorf("TS unzip order differs from projKeys: %v vs %v", tsFiles.Keys, tsKeys)
	}
	// 整个 zip（清零时间戳 + project.json 载荷）逐字节比对；project.json 载荷只差 MNote 键序，上面已做语义等价校验
	if a, b := normalizeZipTimes(maskZipEntry(proj, "project.json")), normalizeZipTimes(maskZipEntry(tsZip, "project.json")); !bytes.Equal(a, b) {
		t.Errorf("projZip structure mismatch: %s", hexDiff(a, b))
	}

	// 读回
	loaded, err := LoadProjectFile(proj)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Meta.Info, meta.Info) {
		t.Errorf("loaded info mismatch: %+v", loaded.Meta.Info)
	}
	if !bytes.Equal(loaded.Meta.Cover, meta.Cover) || !bytes.Equal(loaded.Audio, []byte{7, 7}) || loaded.AudioName == nil || *loaded.AudioName != "bgm.m4a" || loaded.KeyName != "K2" {
		t.Errorf("loaded meta mismatch: %+v", loaded)
	}
	if !bytes.Equal(loaded.Base.M["pre"], []byte{1, 2, 3}) || !bytes.Equal(loaded.Base.M["title_b"], []byte{4, 5}) {
		t.Errorf("loaded base=%v", loaded.Base)
	}
	for _, d := range chart.DIFFS {
		if !reflect.DeepEqual(loaded.Charts[d], charts[d]) {
			t.Errorf("loaded chart %s mismatch", d)
		}
	}
}

func TestOracleMigrate(t *testing.T) {
	o := loadOracle(t)
	type tsProject struct {
		Version int `json:"version"`
		Meta    struct {
			Info Info `json:"info"`
		} `json:"meta"`
		Charts    map[string]*chart.ChartData `json:"charts"`
		AudioName *string                     `json:"audioName"`
		KeyName   string                      `json:"keyName"`
	}
	inputs := []struct {
		key string
		src string
	}{
		{"migrate1", `{}`},
		{"migrate2", `{"charts":{"Hard":{"notes":[{"id":"n1","side":"red","lane":0,"time":1000,"kind":"note"}]}},"audioName":"bgm.m4a"}`},
		{"migrate3", `{"meta":{"info":{"id":123,"title":"T"}},"charts":{"Basic":{"notes":[],"chains":[["a","b"],"bad",5],"bpmEvents":[{"time":0,"bpm":180},{"time":"x","bpm":2},null,{"time":500,"bpm":90}],"links":[{"from":"a","to":"b"},{"from":"","to":"x"}],"version":11,"flyTime":-3},"Hard":{"bpmEvents":[{"time":0,"bpm":0}],"version":"14"}},"keyName":"K2"}`},
	}
	for _, tc := range inputs {
		ts := tsProject{}
		if err := json.Unmarshal(o.raw(t, tc.key), &ts); err != nil {
			t.Fatalf("%s decode %v", tc.key, err)
		}
		got, err := MigrateProject([]byte(tc.src))
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		if got.Version != ts.Version || got.KeyName != ts.KeyName {
			t.Errorf("%s version/key: TS %d/%s Go %d/%s", tc.key, ts.Version, ts.KeyName, got.Version, got.KeyName)
		}
		if (got.AudioName == nil) != (ts.AudioName == nil) || (got.AudioName != nil && *got.AudioName != *ts.AudioName) {
			t.Errorf("%s audioName: TS %v Go %v", tc.key, ts.AudioName, got.AudioName)
		}
		if !reflect.DeepEqual(got.Info, ts.Meta.Info) {
			a, _ := json.Marshal(ts.Meta.Info)
			b, _ := json.Marshal(got.Info)
			t.Errorf("%s info mismatch\n TS %s\n Go %s", tc.key, a, b)
		}
		for _, d := range chart.DIFFS {
			tsChart, hasTS := ts.Charts[string(d)]
			if !hasTS {
				if _, hasGo := got.Charts[d]; hasGo {
					t.Errorf("%s chart %s: TS 无此难度，Go 却生成了空难度", tc.key, d)
				}
				continue
			}
			if !reflect.DeepEqual(got.Charts[d], tsChart) {
				a, _ := json.Marshal(ts.Charts[string(d)])
				b, _ := json.Marshal(got.Charts[d])
				t.Errorf("%s chart %s mismatch\n TS %s\n Go %s", tc.key, d, a, b)
			}
		}
	}
}

func TestOracleExport(t *testing.T) {
	o := loadOracle(t)
	charts := oracleCharts()
	raw := NewOrderedBytes()
	raw.Set("pre", []byte{1, 2})
	exp, err := ExportPackage(ExportOptions{
		Raw:        raw,
		Audio:      []byte{9, 9, 9},
		Meta:       ProjectMeta{Info: oracleMetaInfo()},
		Charts:     charts,
		Key:        K1,
		DurationMs: 60000,
	})
	if err != nil {
		t.Fatal(err)
	}
	tsZip := o.hexBytes(t, "exportZip")
	goFiles, err := Unzip(exp)
	if err != nil {
		t.Fatal(err)
	}
	var tsKeys []string
	json.Unmarshal(o.raw(t, "exportKeys"), &tsKeys)
	if !reflect.DeepEqual(goFiles.Keys, tsKeys) {
		t.Errorf("export entry order: TS %v Go %v", tsKeys, goFiles.Keys)
	}
	var tsEntries map[string]string
	json.Unmarshal(o.raw(t, "exportEntries"), &tsEntries)
	for name, wantHex := range tsEntries {
		gotHex := hex.EncodeToString(goFiles.M[name])
		if gotHex != wantHex {
			got, _ := hex.DecodeString(gotHex)
			want, _ := hex.DecodeString(wantHex)
			t.Errorf("export entry %s mismatch: %s", name, hexDiff(got, want))
		}
	}
	if a, b := normalizeZipTimes(exp), normalizeZipTimes(tsZip); !bytes.Equal(a, b) {
		t.Errorf("exportZip structure mismatch: %s", hexDiff(a, b))
	}

	// 空包 + 只有音频
	empty := map[chart.Difficulty]*chart.ChartData{
		chart.Basic:  chart.EmptyChart(150),
		chart.Medium: chart.EmptyChart(150),
		chart.Hard:   chart.EmptyChart(150),
	}
	expEmpty, err := ExportPackage(ExportOptions{
		Raw:    NewOrderedBytes(),
		Audio:  []byte{9, 9, 9},
		Meta:   ProjectMeta{Info: Info{}},
		Charts: empty,
		Key:    K2,
	})
	if err != nil {
		t.Fatal(err)
	}
	tsEmpty := o.hexBytes(t, "exportEmptyZip")
	if a, b := normalizeZipTimes(expEmpty), normalizeZipTimes(tsEmpty); !bytes.Equal(a, b) {
		t.Errorf("exportEmptyZip structure mismatch: %s", hexDiff(a, b))
	}
	goEmptyFiles, _ := Unzip(expEmpty)
	var tsEmptyKeys []string
	json.Unmarshal(o.raw(t, "exportEmptyKeys"), &tsEmptyKeys)
	if !reflect.DeepEqual(goEmptyFiles.Keys, tsEmptyKeys) {
		t.Errorf("exportEmpty order: TS %v Go %v", tsEmptyKeys, goEmptyFiles.Keys)
	}
}

func TestOracleValidate(t *testing.T) {
	o := loadOracle(t)
	bad := &chart.ChartData{
		Notes: []chart.MNote{
			{ID: "a", Side: chart.SideRed, Lane: 0, Time: -5, Kind: chart.KindNote},
			{ID: "a", Side: chart.SideRed, Lane: 9, Time: 1000, Kind: chart.KindNote, Top: chart.Bool(true), Random: chart.Bool(true), Vo: chart.Bool(true)},
			{ID: "b", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindLong, LongTime: chart.Num(0)},
			{ID: "c", Side: chart.SideRed, Lane: 0, Time: 2000, Kind: chart.KindLong, LongTime: chart.Num(40000)},
			{ID: "s", Side: chart.SideBlue, Lane: 0, Time: 3000, Kind: chart.KindSlide, SlidePath: []chart.SlidePoint{{Lane: 0, Time: 3000}, {Lane: 9, Time: 2900}}},
			{ID: "d", Side: chart.SideRed, Lane: 1, Time: 2500, Kind: chart.KindNote},
		},
		Chains:    [][]string{{"a", "b"}, {"a", "zz"}, {"d"}},
		BpmEvents: []chart.BpmEvent{{Time: -1, Bpm: 0}},
		Links:     []chart.Link{{From: "a", To: "zz"}, {From: "a", To: "a"}, {From: "a", To: "b"}},
		Version:   14,
		FlyTime:   2400,
	}
	issues := ValidateChart(bad)
	checkTS(t, "validateBad", o.raw(t, "validateBad"), func() any { return &[]Issue{} }, issues)
	var tsHasErr bool
	json.Unmarshal(o.raw(t, "validateBadHasError"), &tsHasErr)
	if HasError(issues) != tsHasErr {
		t.Errorf("hasError: TS %v Go %v", tsHasErr, HasError(issues))
	}
}

func TestOracleGridSnap(t *testing.T) {
	o := loadOracle(t)
	evs := []chart.BpmEvent{{Time: 0, Bpm: 120}, {Time: 3500, Bpm: 180}, {Time: 8000, Bpm: 0}, {Time: 12000, Bpm: 90}}
	type gridOut struct {
		Lines []chart.GridLine `json:"lines"`
		Bars  []chart.GridBar  `json:"bars"`
	}
	g1 := chart.BuildGrid(chart.GridOptions{Events: evs, Quant: 16, Zoom: 1, From: 0, To: 20000, JudgeY: 300, PxPerMs: 76.0 / 500.0, EndTime: 20000})
	checkTS(t, "grid", o.raw(t, "grid"), func() any { return &gridOut{} }, gridOut{g1.Lines, g1.Bars})
	g2 := chart.BuildGrid(chart.GridOptions{Events: evs, Quant: 12, Zoom: 0.25, From: 500, To: 20000, JudgeY: 0, PxPerMs: 0.01, EndTime: 16000})
	checkTS(t, "grid2", o.raw(t, "grid2"), func() any { return &gridOut{} }, gridOut{g2.Lines, g2.Bars})
	g3 := chart.BuildGrid(chart.GridOptions{Events: nil, Quant: 16, Zoom: 1, From: -100, To: 3000, JudgeY: 0, PxPerMs: 0.15, EndTime: 0})
	checkTS(t, "gridEmpty", o.raw(t, "gridEmpty"), func() any { return &gridOut{} }, gridOut{g3.Lines, g3.Bars})

	var barsOut [][]float64
	json.Unmarshal(o.raw(t, "bars"), &barsOut)
	for i, e := range evs {
		if got := float64(chart.BarAt(evs, e.Time)); got != barsOut[i][1] || float64(chart.BarAt(evs, e.Time+1)) != barsOut[i][2] {
			t.Errorf("barAt %d: TS %v Go [%v %v]", i, barsOut[i], chart.BarAt(evs, e.Time), chart.BarAt(evs, e.Time+1))
		}
	}
	type snapOut struct {
		Bpm   []float64 `json:"bpm"`
		Step  float64   `json:"step"`
		Snaps []float64 `json:"snaps"`
	}
	goSnap := snapOut{Step: chart.SnapStepMs(evs, 1000, 16)}
	for _, e := range evs {
		goSnap.Bpm = append(goSnap.Bpm, chart.BpmAt(evs, e.Time))
	}
	for _, tt := range []float64{130, 160, 4040, 7900, 12050} {
		goSnap.Snaps = append(goSnap.Snaps, chart.SnapTime(evs, tt, 16))
	}
	checkTS(t, "snap", o.raw(t, "snap"), func() any { return &snapOut{} }, goSnap)
}

func oracleNC() []chart.MNote {
	return []chart.MNote{
		{ID: "a", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "b", Side: chart.SideRed, Lane: 2, Time: 1200, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "c", Side: chart.SideBlue, Lane: 4, Time: 1300, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "d", Side: chart.SideRed, Lane: 5, Time: 1400, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "sl", Side: chart.SideBlue, Lane: 1, Time: 900, Kind: chart.KindSlide, SlidePath: []chart.SlidePoint{{Lane: 1, Time: 900}, {Lane: 3, Time: 1100}}, SlideTo: &chart.SlidePoint{Lane: 3, Time: 1100}},
	}
}

func TestOracleChartLogic(t *testing.T) {
	o := loadOracle(t)
	nc := oracleNC()

	// planChain
	type tsPlan struct {
		Ok     bool               `json:"ok"`
		Group  []string           `json:"group"`
		Relane map[string]float64 `json:"relane"`
		Error  *string            `json:"error"`
	}
	toPlan := func(p chart.ChainPlan) tsPlan {
		out := tsPlan{Ok: p.Ok, Group: p.Group, Relane: p.Relane}
		if p.Error != "" {
			e := p.Error
			out.Error = &e
		}
		return out
	}
	checkTS(t, "planChain1", o.raw(t, "planChain1"), func() any { return &tsPlan{} }, toPlan(chart.PlanChain(nc, []string{"d", "a", "b", "zz"})))
	checkTS(t, "planChain2", o.raw(t, "planChain2"), func() any { return &tsPlan{} }, toPlan(chart.PlanChain(nc, []string{"a", "d"})))

	// clipboard
	clip := chart.CopyNotes(nc, []string{"a", "b", "sl"}, []chart.Link{{From: "a", To: "b"}, {From: "a", To: "sl"}}, [][]string{{"a", "b"}, {"b", "sl"}, {"a", "zz"}})
	if clip == nil {
		t.Fatal("clip nil")
	}
	checkTS(t, "clip", o.raw(t, "clip"), func() any { return &chart.Clip{} }, *clip)
	paste := chart.PasteNotes(clip, 5000, func(i int) string { return "p" + itoa(i) }, 2)
	checkTS(t, "paste", o.raw(t, "paste"), func() any { return &chart.PasteResult{} }, paste)

	// slideEdit
	sl := nc[4]
	checkTS(t, "slideAppend", o.raw(t, "slideAppend"), func() any { return &chart.MNote{} }, chart.AppendSlideNode(sl, 5, 1000))
	app := chart.AppendSlideNode(sl, 5, 1000)
	checkTS(t, "slideRemove0", o.raw(t, "slideRemove0"), func() any { return &chart.MNote{} }, chart.RemoveSlideNode(app, 0))
	checkTS(t, "slideRemove1", o.raw(t, "slideRemove1"), func() any { return &chart.MNote{} }, chart.RemoveSlideNode(app, 1))
	var findWant []int
	json.Unmarshal(o.raw(t, "findSlide"), &findWant)
	findGot := []int{chart.FindSlideNode(&sl, 3, 1110, 40), chart.FindSlideNode(&sl, 3, 1300, 40)}
	if !reflect.DeepEqual(findGot, findWant) {
		t.Errorf("findSlide: TS %v Go %v", findWant, findGot)
	}

	// hitSound
	checkTS(t, "hitSoundRed", o.raw(t, "hitSoundRed"), func() any { return &[]chart.SoundEvent{} }, chart.HitSoundEvents(nc, chart.SideRed))
	checkTS(t, "hitSoundBlue", o.raw(t, "hitSoundBlue"), func() any { return &[]chart.SoundEvent{} }, chart.HitSoundEvents(nc, chart.SideBlue))
	var nullWant []chart.SoundEvent
	json.Unmarshal(o.raw(t, "hitSoundNull"), &nullWant)
	nullGot := chart.HitSoundEvents(nc, "")
	if len(nullGot) == 0 && nullWant == nil {
		// TS [] 解成 nil 切片，两者语义一致（长度为 0）
	} else if !reflect.DeepEqual(nullGot, nullWant) || len(nullGot) != 0 {
		t.Errorf("hitSoundNull mismatch: %v", nullGot)
	}
	toggleWant := []chart.SideSound{}
	json.Unmarshal(o.raw(t, "toggle"), &toggleWant)
	toggleGot := []chart.SideSound{
		chart.ToggleSideSound(chart.SideSound{}, chart.SideRed),
		chart.ToggleSideSound(chart.SideSound{Red: true}, chart.SideBlue),
		chart.ToggleSideSound(chart.SideSound{Blue: true}, chart.SideBlue),
	}
	if !reflect.DeepEqual(toggleGot, toggleWant) {
		t.Errorf("toggle: TS %+v Go %+v", toggleWant, toggleGot)
	}

	// boxSelect / chainSelect
	var boxWant []string
	json.Unmarshal(o.raw(t, "box"), &boxWant)
	gotBox := chart.NotesInRect(nc, chart.BoxRect{X1: 0, X2: 2000, FromTime: 0, ToTime: 2000}, "")
	var gotBoxIDs []string
	for _, n := range gotBox {
		gotBoxIDs = append(gotBoxIDs, n.ID)
	}
	if !reflect.DeepEqual(gotBoxIDs, boxWant) {
		t.Errorf("box: TS %v Go %v", boxWant, gotBoxIDs)
	}
	var boxSplitWant []string
	json.Unmarshal(o.raw(t, "boxSplit"), &boxSplitWant)
	gotSplit := chart.NotesInRect(nc, chart.BoxRect{X1: chart.MainLaneX(chart.SideRed, 0, "split"), X2: chart.MainLaneX(chart.SideRed, 6, "split"), FromTime: 0, ToTime: 2000}, "split")
	var gotSplitIDs []string
	for _, n := range gotSplit {
		gotSplitIDs = append(gotSplitIDs, n.ID)
	}
	if !reflect.DeepEqual(gotSplitIDs, boxSplitWant) {
		t.Errorf("boxSplit: TS %v Go %v", boxSplitWant, gotSplitIDs)
	}
	var chainCandWant []string
	json.Unmarshal(o.raw(t, "chainCand"), &chainCandWant)
	gotCand := chart.ChainCandidates(nc, chart.ChainRect{Side: "red", Top: false, X1: chart.MainLaneX(chart.SideRed, 2, ""), X2: chart.MainLaneX(chart.SideRed, 2, ""), FromTime: 0, ToTime: 2000}, "")
	var gotCandIDs []string
	for _, n := range gotCand {
		gotCandIDs = append(gotCandIDs, n.ID)
	}
	if !reflect.DeepEqual(gotCandIDs, chainCandWant) {
		t.Errorf("chainCand: TS %v Go %v", chainCandWant, gotCandIDs)
	}

	// geometry
	type lanesOut struct {
		CellsRed   []chart.LaneCell `json:"cellsRed"`
		CellsBlue  []chart.LaneCell `json:"cellsBlue"`
		CellsSplit []chart.LaneCell `json:"cellsSplit"`
		MainRed    []float64        `json:"mainRed"`
		MainBlue   []float64        `json:"mainBlue"`
		TopRed     []float64        `json:"topRed"`
		TopBlue    []float64        `json:"topBlue"`
		SplitMain  []float64        `json:"splitMain"`
		SplitTop   []float64        `json:"splitTop"`
	}
	var lanes lanesOut
	json.Unmarshal(o.raw(t, "lanesX"), &lanes)
	goLanes := lanesOut{
		CellsRed:   chart.LaneCells(chart.SideRed, ""),
		CellsBlue:  chart.LaneCells(chart.SideBlue, ""),
		CellsSplit: chart.LaneCells(chart.SideRed, "split"),
	}
	for i := 0; i < 7; i++ {
		goLanes.MainRed = append(goLanes.MainRed, chart.MainLaneX(chart.SideRed, i, ""))
		goLanes.MainBlue = append(goLanes.MainBlue, chart.MainLaneX(chart.SideBlue, i, ""))
		goLanes.SplitMain = append(goLanes.SplitMain, chart.MainLaneX(chart.SideRed, i, "split"))
	}
	for i := 0; i < 3; i++ {
		goLanes.TopRed = append(goLanes.TopRed, chart.TopLaneX(chart.SideRed, i, ""))
		goLanes.TopBlue = append(goLanes.TopBlue, chart.TopLaneX(chart.SideBlue, i, ""))
		goLanes.SplitTop = append(goLanes.SplitTop, chart.TopLaneX(chart.SideBlue, i, "split"))
	}
	// 解出来的 i 缺失 vs Go 指针：直接做 JSON 归一比较
	wantJSON, _ := json.Marshal(lanes)
	gotJSON, _ := json.Marshal(goLanes)
	if string(wantJSON) != string(gotJSON) {
		t.Errorf("lanesX mismatch\n TS %s\n Go %s", wantJSON, gotJSON)
	}
}

func TestOraclePlacementBpm(t *testing.T) {
	o := loadOracle(t)
	evs := []chart.BpmEvent{{Time: 0, Bpm: 120}, {Time: 3500, Bpm: 180}, {Time: 8000, Bpm: 0}, {Time: 12000, Bpm: 90}}
	var arr []json.RawMessage
	json.Unmarshal(o.raw(t, "placement"), &arr)
	if len(arr) != 11 {
		t.Fatalf("placement len=%d", len(arr))
	}
	checkTS(t, "patchPlacement.den", arr[0], func() any { return &chart.Placement{} }, chart.PatchPlacement(chart.Placement{Num: 5, Den: 4}, chart.PlacementPatch{Den: fptr(3)}))
	checkTS(t, "patchPlacement.vo", arr[1], func() any { return &chart.Placement{} }, chart.PatchPlacement(chart.Placement{Num: 5, Den: 4, Vo: true, Random: true}, chart.PlacementPatch{Vo: bptr(false)}))
	noteIn := chart.MNote{ID: "x", Side: chart.SideRed, Lane: 3, Time: 1000, Kind: chart.KindNote, Top: chart.Bool(true), Vo: chart.Bool(false), Random: chart.Bool(false)}
	// TS 输入没有 id/side/kind/time，仅这些字段：用最小对象对照
	minNote := chart.MNote{Lane: 3, Top: chart.Bool(true), Vo: chart.Bool(false), Random: chart.Bool(false)}
	gotNote := chart.ApplyPlacementToNote(minNote, chart.NotePlacementPatch{Random: bptr(true)})
	checkTS(t, "applyPlacementToNote", arr[2], func() any { return &chart.MNote{} }, gotNote)
	_ = noteIn
	checkTS(t, "speedOfNote.explicit", arr[3], func() any { return &chart.NoteSpeed{} }, chart.SpeedOfNote(1000, fptr(2000), evs, 2400, fptr(8)))
	checkTS(t, "speedOfNote.auto", arr[4], func() any { return &chart.NoteSpeed{} }, chart.SpeedOfNote(1000, nil, evs, 2400, nil))
	var f5, f6, f7, f8 float64
	json.Unmarshal(arr[5], &f5)
	json.Unmarshal(arr[6], &f6)
	json.Unmarshal(arr[7], &f7)
	json.Unmarshal(arr[8], &f8)
	if got := chart.SpeedNumAfterDrag(5, 80, -80); got != f5 {
		t.Errorf("speedNumAfterDrag[5]: TS %v Go %v", f5, got)
	}
	if got := chart.SpeedNumAfterDrag(0.5, 0, 40); got != f6 {
		t.Errorf("speedNumAfterDrag[6]: TS %v Go %v", f6, got)
	}
	// beatsToFraction 返回 {num, den}
	checkTS(t, "beatsToFraction(5.25)", arr[7], func() any { return &chart.Fraction{} }, chart.BeatsToFraction(5.25, nil))
	checkTS(t, "beatsToFraction(5.1)", arr[8], func() any { return &chart.Fraction{} }, chart.BeatsToFraction(5.1, nil))
	var s9, s10 string
	json.Unmarshal(arr[9], &s9)
	json.Unmarshal(arr[10], &s10)
	if got := chart.FormatNum(5.1); got != s9 {
		t.Errorf("formatNum(5.1): TS %q Go %q", s9, got)
	}
	if got := chart.FormatNum(5.12345); got != s10 {
		t.Errorf("formatNum(5.12345): TS %q Go %q", s10, got)
	}

	// bpmEdit
	type bpmEditOut struct {
		Upsert    []chart.BpmEvent `json:"upsert"`
		UpsertNew []chart.BpmEvent `json:"upsertNew"`
		Set       [][]chart.BpmEvent `json:"set"`
		Range     chart.BpmRange   `json:"range"`
		FromChart []chart.BpmEvent `json:"fromChart"`
	}
	type tsBpm struct {
		Upsert    []chart.BpmEvent   `json:"upsert"`
		UpsertNew []chart.BpmEvent   `json:"upsertNew"`
		Set       [][]chart.BpmEvent `json:"set"`
		Range     chart.BpmRange     `json:"range"`
		FromChart []chart.BpmEvent   `json:"fromChart"`
	}
	var tsB tsBpm
	if err := json.Unmarshal(o.raw(t, "bpmEdit"), &tsB); err != nil {
		t.Fatal(err)
	}
	be := []chart.BpmEvent{{Time: 0, Bpm: 150}, {Time: 1000, Bpm: 180}, {Time: 2000, Bpm: 120}}
	goB := tsBpm{
		Upsert:    chart.UpsertBpm(be, 1000.4, 90.12345),
		UpsertNew: chart.UpsertBpm(be, 1500.6, 200),
		Set: [][]chart.BpmEvent{
			chart.SetBpmTimeAt(be, 1, 5000),
			chart.SetBpmTimeAt(be, 1, -50),
			chart.SetBpmTimeAt(be, 0, -100),
		},
		Range:     chart.BpmRangeFromCharts(oracleCharts()),
		FromChart: chart.BpmEventsFromChart(150, []chart.BpmEvent{{Time: 500, Bpm: 150}, {Time: 100, Bpm: 180}}),
	}
	if !reflect.DeepEqual(goB, tsB) {
		a, _ := json.Marshal(tsB)
		b, _ := json.Marshal(goB)
		t.Errorf("bpmEdit mismatch\n TS %s\n Go %s", a, b)
	}
	_ = bpmEditOut{}
}

func fptr(v float64) *float64 { return &v }
func bptr(v bool) *bool       { return &v }