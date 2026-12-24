package rb

import (
	"os"
	"path/filepath"
	"testing"

	"rbeditor/internal/chart"
)

func loadSpecialSample(t *testing.T, name string) (*RbPackage, []byte) {
	t.Helper()
	p := filepath.Join(`E:\下载\动感弹珠 rb 谱面\RB plus 官谱合集\官谱`, name)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("官谱样本不存在: %v", err)
	}
	pkg, err := LoadRbPackage(data)
	if err != nil {
		t.Fatalf("LoadRbPackage(%s): %v", name, err)
	}
	return pkg, data
}

// TestLoadSpecialOnlyPackage：K2 官谱中只有 SPECIAL 谱面的包（info.Options.note_bas2），
// note_bas2 必须解析成 Special，旧底稿 note_bas 不再冒充 Basic，等级从 Basic 迁到 Special。
func TestLoadSpecialOnlyPackage(t *testing.T) {
	p, _ := loadSpecialSample(t, "FLOWER [100050202].rb")
	sp := p.Charts[chart.Special]
	if sp == nil || len(sp.Notes) == 0 {
		t.Fatalf("FLOWER Special 未解析: charts=%v", chartKeys(p.Charts))
	}
	if p.Charts[chart.Basic] != nil || p.Charts[chart.Medium] != nil || p.Charts[chart.Hard] != nil {
		t.Fatalf("单 SPECIAL 包不应保留旧 Basic/Medium/Hard: keys=%v", chartKeys(p.Charts))
	}
	if p.Info.SpecialEntry != "note_bas2" {
		t.Fatalf("SpecialEntry=%q want note_bas2", p.Info.SpecialEntry)
	}
	if p.Info.Levels == nil || p.Info.Levels.Special != 11 || p.Info.Levels.Basic != 0 {
		t.Fatalf("Levels=%+v want Special=11 Basic=0", p.Info.Levels)
	}
	if len(sp.Notes) != 1690 {
		t.Fatalf("FLOWER Special notes=%d want 1690", len(sp.Notes))
	}
}

// TestLoadSpecialAlongsideThreeDiffs：note_har2 包（AXIS / FUJIMORI）在保留三难度的同时新增 Special。
func TestLoadSpecialAlongsideThreeDiffs(t *testing.T) {
	p, _ := loadSpecialSample(t, "AXIS.rb")
	if p.Info.SpecialEntry != "note_har2" {
		t.Fatalf("AXIS SpecialEntry=%q want note_har2", p.Info.SpecialEntry)
	}
	for _, d := range []chart.Difficulty{chart.Basic, chart.Medium, chart.Hard, chart.Special} {
		if c := p.Charts[d]; c == nil || len(c.Notes) == 0 {
			t.Fatalf("AXIS %s 缺失: keys=%v", d, chartKeys(p.Charts))
		}
	}
	if p.Info.Levels == nil || p.Info.Levels.Special <= 0 || p.Info.Levels.Hard <= 0 {
		t.Fatalf("AXIS Levels=%+v", p.Info.Levels)
	}
	if len(p.Charts[chart.Special].Notes) != len(p.Charts[chart.Hard].Notes) {
		t.Fatalf("AXIS Special=%d Hard=%d", len(p.Charts[chart.Special].Notes), len(p.Charts[chart.Hard].Notes))
	}
}

// TestSpecialPackageExportRoundTrip：导出后再读回，SPECIAL 与 Options 标记必须保留。
func TestSpecialPackageExportRoundTrip(t *testing.T) {
	p, _ := loadSpecialSample(t, "FLOWER [100050202].rb")
	charts := map[chart.Difficulty]*chart.ChartData{}
	for d, rc := range p.Charts {
		if rc == nil {
			continue
		}
		notes := ChartToNotes(rc, 1)
		bpms := make([]chart.BpmEvent, 0, len(rc.Bpms))
		for _, b := range rc.Bpms {
			bpms = append(bpms, chart.BpmEvent{Time: float64(b.Time), Bpm: b.Bpm})
		}
		charts[d] = &chart.ChartData{
			Notes: notes, Chains: ChartChains(rc), Links: ChartLinks(rc),
			BpmEvents: chart.BpmEventsFromChart(rc.Bpm, bpms),
			Version:   float64(rc.Version), FlyTime: chart.CommonFly(notes, 2400),
		}
	}
	exp, err := ExportPackage(ExportOptions{
		Raw:    p.Raw,
		Meta:   ProjectMeta{Info: p.Info, Cover: p.Cover},
		Charts: charts,
		Audio:  p.Bgm,
	})
	if err != nil {
		t.Fatalf("ExportPackage: %v", err)
	}
	p2, err := LoadRbPackage(exp)
	if err != nil {
		t.Fatalf("reload exported: %v", err)
	}
	if p2.Charts[chart.Special] == nil || len(p2.Charts[chart.Special].Notes) != 1690 || p2.Info.SpecialEntry != "note_bas2" {
		t.Fatalf("导出后 Special 丢失: keys=%v entry=%q", chartKeys(p2.Charts), p2.Info.SpecialEntry)
	}
	if p2.Charts[chart.Basic] != nil || p2.Charts[chart.Medium] != nil || p2.Charts[chart.Hard] != nil {
		t.Fatalf("导出后重新读入出现伪难度: keys=%v", chartKeys(p2.Charts))
	}
}

func chartKeys(m map[chart.Difficulty]*RbChart) []string {
	out := []string{}
	for k, v := range m {
		if v != nil {
			out = append(out, string(k))
		}
	}
	return out
}
