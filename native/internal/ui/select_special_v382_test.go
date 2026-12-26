package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// TestSelectScanConvertedSpecialDir 扫描转换后的官方悠久 Special 曲库：
// 应得到 24 首完整 .rb（18 首带 Special），曲名/艺术家/等级/封面/BPM 与 catalog 一致；
// 第二次扫描命中缓存，不重新解析任何文件。
func TestSelectScanConvertedSpecialDir(t *testing.T) {
	dir := `E:\下载\动感弹珠 rb 谱面\悠久Special`
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Skipf("转换目录不存在: %s", dir)
	}
	tmp := t.TempDir()
	selectScanCachePathOverride = func() string { return filepath.Join(tmp, "cache.json") }
	defer func() {
		selectScanCachePathOverride = nil
		selectScanParseHook = nil
	}()

	var songs []*selectSong
	scanSelectDir(dir, false, func() bool { return false },
		func(m selectScanMsg) {
			if m.kind == selectMsgSong && m.song != nil {
				songs = append(songs, m.song)
			}
		}, func(m selectScanMsg) {})
	if len(songs) != 24 {
		t.Fatalf("转换曲库应扫描出 24 首，实际 %d", len(songs))
	}
	withSpecial, withCover := 0, 0
	for _, so := range songs {
		if so.Kind != "rb" || so.Title == "" || so.Artist == "" || so.Bpm <= 0 {
			t.Fatalf("条目字段不完整: %+v", so)
		}
		if len(so.Cover) == 0 || !isPNG(so.Cover) {
			t.Fatalf("%s 缺少封面", so.Title)
		}
		withCover++
		if so.Has[3] {
			withSpecial++
			if !so.Known[3] || so.Levels[3] <= 0 {
				t.Fatalf("%s 的 Special 等级未知", so.Title)
			}
		}
	}
	if withSpecial != 18 {
		t.Fatalf("含 Special 的歌曲应为 18 首，实际 %d", withSpecial)
	}
	if withCover != 24 {
		t.Fatalf("带封面歌曲应为 24 首，实际 %d", withCover)
	}

	// 随机抽一个带 Special 的包验证谱面/音频/预览可读，且 Special 含 SwitchLong 音符。
	var specialPath string
	for _, so := range songs {
		if so.Has[3] && so.Title == "カラフルミニッツ" {
			specialPath = so.Path
			break
		}
	}
	if specialPath == "" {
		t.Fatal("未找到 カラフルミニッツ")
	}
	data, err := os.ReadFile(specialPath)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := rb.LoadRbPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	sp := pkg.Charts[chart.Special]
	if sp == nil {
		t.Fatal("Special 谱面未解析")
	}
	sw := 0
	for _, n := range sp.Notes {
		if n.Type == 4 {
			sw++
		}
	}
	if sw == 0 {
		t.Fatal("カラフルミニッツ Special 应包含 SwitchLong 音符")
	}
	if len(pkg.Bgm) == 0 || audio.GameAudioIssue(pkg.Bgm) != "" {
		t.Fatalf("bgm 不合规: %s", audio.GameAudioIssue(pkg.Bgm))
	}
	if pre, err := rb.ExtractPreview(data); err != nil || len(pre) == 0 {
		t.Fatalf("预览音频缺失: err=%v len=%d", err, len(pre))
	}

	// 第二次扫描应全部命中缓存。
	selectScanParseHook = func(path string) { t.Fatalf("未变化文件不应重新解析: %s", path) }
	again := 0
	scanSelectDir(dir, false, func() bool { return false },
		func(m selectScanMsg) {
			if m.kind == selectMsgSong && m.song != nil {
				again++
			}
		}, func(m selectScanMsg) {})
	if again != 24 {
		t.Fatalf("第二次扫描应仍为 24 首，实际 %d", again)
	}
}

// TestConvertedSpecialMatchesPlySource 逐个难度核对转换后的 .rb 与官方 .ply 源谱面：
// 音符总数与 SwitchLong(type4) 数量必须完全一致，确保 Special 谱面没有在转换中丢失/降级。
func TestConvertedSpecialMatchesPlySource(t *testing.T) {
	assets := `E:\000 app\RB_悠久\assets`
	convDir := `E:\下载\动感弹珠 rb 谱面\悠久Special`
	if st, err := os.Stat(assets); err != nil || !st.IsDir() {
		t.Skip("无悠久素材目录")
	}
	if st, err := os.Stat(convDir); err != nil || !st.IsDir() {
		t.Skip("无转换目录")
	}
	catRaw, err := os.ReadFile(filepath.Join(assets, "catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cat []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(catRaw, &cat); err != nil {
		t.Fatal(err)
	}
	chartFiles, _ := filepath.Glob(filepath.Join(assets, "charts", "*.ply"))
	src := map[string][4]string{} // id → b/m/h/wh 路径
	for _, p := range chartFiles {
		name := filepath.Base(p)
		i := strings.Index(name, "_")
		if i <= 0 {
			continue
		}
		id := name[:i]
		base := strings.TrimSuffix(name, ".ply")
		d := -1
		for _, s := range []struct {
			suf string
			d   int
		}{{"_wh", 3}, {"_w", 3}, {"_s", 3}, {"_b", 0}, {"_m", 1}, {"_h", 2}} {
			if strings.HasSuffix(base, s.suf) {
				d = s.d
				break
			}
		}
		if d >= 0 {
			a := src[id]
			a[d] = p
			src[id] = a
		}
	}
	checked, special := 0, 0
	for _, so := range cat {
		paths := src[so.ID]
		name := so.Title
		for _, r := range `<>:"/\|?*` {
			name = strings.ReplaceAll(name, string(r), "_")
		}
		name = strings.TrimRight(strings.TrimSpace(name), ". ")
		data, err := os.ReadFile(filepath.Join(convDir, name+".rb"))
		if err != nil {
			t.Fatalf("%s: 读取转换包失败: %v", so.ID, err)
		}
		pkg, err := rb.LoadRbPackage(data)
		if err != nil {
			t.Fatalf("%s: 解析转换包失败: %v", so.ID, err)
		}
		for d, p := range paths {
			if p == "" {
				continue
			}
			sdata, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			sc, err := rb.ParseRbff(sdata)
			if err != nil {
				t.Fatal(err)
			}
			dc := []chart.Difficulty{chart.Basic, chart.Medium, chart.Hard, chart.Special}[d]
			back := pkg.Charts[dc]
			if back == nil {
				t.Fatalf("%s: 转换包缺少 %s", so.ID, dc)
			}
			srcSwitch, backSwitch := 0, 0
			for _, n := range sc.Notes {
				if n.Type == 4 {
					srcSwitch++
				}
			}
			for _, n := range back.Notes {
				if n.Type == 4 {
					backSwitch++
				}
			}
			if len(back.Notes) != len(sc.Notes) || backSwitch != srcSwitch {
				t.Fatalf("%s %s: 音符数 %d→%d，SwitchLong %d→%d", so.ID, dc, len(sc.Notes), len(back.Notes), srcSwitch, backSwitch)
			}
			if d == 3 {
				special++
			}
		}
		checked++
	}
	if checked != 24 || special != 18 {
		t.Fatalf("核对数量异常: checked=%d special=%d", checked, special)
	}
	t.Logf("核对 %d 首歌曲、%d 张 Special 谱面：音符数与 SwitchLong 数量全部一致", checked, special)
}