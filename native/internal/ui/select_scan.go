package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// v3.64 选曲画面：歌曲目录扫描。
//
// 用户手动选择一个歌曲目录（可包含子目录），扫描其中的 .rb 歌曲包、.rbproj 工程与
// .ply（悠久 RBFF 裸谱面，按同名 _b/_m/_h/_w 合并成一首歌）；在后台 goroutine 里
// 解析曲名/艺术家/BPM/各难度等级/封面，边扫边通过 channel 回传给界面。

var selectDiffs = [4]chart.Difficulty{chart.Basic, chart.Medium, chart.Hard, chart.Special}
var selectDiffKeys = [4]string{"b", "m", "h", "wh"}

// selectSong 是选曲列表中的一首歌（对应原版 CatalogSong）。
type selectSong struct {
	Path     string // .rb / .rbproj 路径；.ply 为首个可用难度路径
	Kind     string // "rb" | "rbproj" | "ply"
	Title    string
	Artist   string
	Bpm      int
	Levels   [4]float64
	Has      [4]bool // 该难度是否存在谱面
	Known    [4]bool // 等级是否已知（.ply 无 info，等级未知）
	Cover    []byte  // 歌曲包封面 PNG（可能为 nil）
	CoverTex string  // 懒加载后的渲染器贴图名
	PlyPaths [4]string

	// v3.67：流派 0..6（对齐原版 7 个 GenreNames，未知按原版归 0）；战绩字段供原版 8 种排序与 shibori 筛选占位。
	Genre      int
	Clear      int
	Rank       int
	SkillPoint int
	SkillRate  int
	Version    int // 0 视为当前 6 代（リフレシア=5）
	Favorite   bool

	curDiff int // 当前选中难度 0..3
}

// selectGenreFromMeta 在 .rb / .rbproj info 没有流派字段时，按曲名/艺术家做保守归类：
// 识别明显的东方改编 / VOCALOID / ひなビタ♪ 关键词，其余按原版未知兜底归 0（J-POP & 动漫）。
func selectGenreFromMeta(title, artist string) int {
	t := strings.ToLower(strings.TrimSpace(title + " " + artist))
	if t == "" {
		return 0
	}
	for _, kw := range []string{"ひなビタ", "hinabita", "日向美", "びっと", "bitter sweet"} {
		if strings.Contains(t, kw) {
			return 6 // ひなビタ♪
		}
	}
	for _, kw := range []string{
		"東方", "东方", "touhou", "幻想郷", "幻想乡", "博麗", "博丽", "霊夢", "灵梦", "魔理沙",
		"チルノ", "琪露诺", "sound holic", "cool&create", "豚乙女", "幽閉", "幽闭", "iosys",
		"上海アリス", "zun", "レミリア", "remilia", "フランドール", "flandre", "千年ノ理", "竹取飛翔", "竹取飞翔",
	} {
		if strings.Contains(t, kw) {
			return 4 // 东方改编
		}
	}
	for _, kw := range []string{
		"ボカロ", "vocaloid", "初音ミク", "初音", "鏡音", "镜音", "巡音", "gumi", "メグッポイド", "重音テト", "v flower",
	} {
		if strings.Contains(t, kw) {
			return 5 // VOCALOID
		}
	}
	return 0
}

// EffLevel 返回用于排序/展示的等级：当前难度存在且等级已知时取该等级，否则取已知最高等级。
func (s *selectSong) EffLevel() int {
	if s.Has[s.curDiff] && s.Known[s.curDiff] {
		return int(s.Levels[s.curDiff] + 0.5)
	}
	best := 0
	for i := 0; i < 4; i++ {
		if s.Has[i] && s.Known[i] {
			if lv := int(s.Levels[i] + 0.5); lv > best {
				best = lv
			}
		}
	}
	return best
}

// EffVer 返回谱面所属版本索引（0..5，默认当前 6 代 リフレシア=5）。
func (s *selectSong) EffVer() int {
	if s.Version < 0 || s.Version > 5 || s.Version == 0 {
		return 5
	}
	return s.Version
}

// LevelText 返回某难度等级文字（"12" / "?" / ""）。
func (s *selectSong) LevelText(d int) string {
	if d < 0 || d > 3 || !s.Has[d] {
		return ""
	}
	if !s.Known[d] {
		return "?"
	}
	lv := int(s.Levels[d] + 0.5)
	if lv <= 0 {
		return "?"
	}
	if lv > 15 {
		lv = 15
	}
	return itoa(lv)
}

func pickInitialDiff(has [4]bool) int {
	// 原版默认 Basic，没有则依次 Medium/Hard/Special（单 SPECIAL 谱面自动落到 Special）。
	for _, d := range []int{0, 1, 2, 3} {
		if has[d] {
			return d
		}
	}
	return 0
}

func isPNG(b []byte) bool {
	return len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
}

func selectLevelsFromInfo(lv *rb.Levels) (out [4]float64, known [4]bool) {
	if lv == nil {
		return
	}
	out[0], out[1], out[2], out[3] = lv.Basic, lv.Medium, lv.Hard, lv.Special
	for i := 0; i < 4; i++ {
		known[i] = out[i] > 0
	}
	return
}

func selectBPMFromInfo(info rb.Info, fallback float64) int {
	v := 0.0
	if info.BpmMax != nil && *info.BpmMax > v {
		v = *info.BpmMax
	}
	if info.BpmMin != nil && *info.BpmMin > v {
		v = *info.BpmMin
	}
	if v <= 0 {
		v = fallback
	}
	if v <= 0 {
		return 0
	}
	return int(v + 0.5)
}

func titleFromFile(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	if ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	if base == "" {
		base = "未命名乐曲"
	}
	return base
}

// scanSelectDir 同步扫描 root：对每个可识别歌曲调用 emit(songMsg)；最后调用 doneMsg。
// recursive=false 时只看 root 顶层文件。abort 返回 true 时尽快结束。
func scanSelectDir(root string, recursive bool, abort func() bool, emit func(selectScanMsg), done func(selectScanMsg)) {
	const (
		maxDepth = 6
		// 曲库根目录下目前已有 2700+ 个谱包；缓存生效后首次扫描之外几乎不再解析，
		// 不再用 1500 的上限静默截断后续目录（如 悠久Special / 悠久还原）。
		maxFiles = 20000
	)
	isAborted := func() bool { return abort != nil && abort() }

	type plyGroup struct {
		base  string
		paths [4]string
		order int
	}
	groups := map[string]*plyGroup{}
	groupKeys := []string{}
	var files []string
	groupIdx := 0

	pickGroup := func(path string) (string, int, bool) {
		base := titleFromFile(path)
		lb := strings.ToLower(base)
		d := -1
		stem := base
		for _, suf := range []struct {
			s string
			d int
		}{{"_b", 0}, {"_m", 1}, {"_h", 2}, {"_w", 3}, {"_wh", 3}, {"_s", 3}} {
			if strings.HasSuffix(lb, suf.s) && len(base) > len(suf.s) {
				d = suf.d
				stem = base[:len(base)-len(suf.s)]
				break
			}
		}
		if d < 0 {
			return "", 0, false
		}
		key := strings.ToLower(filepath.Dir(path)) + "|" + strings.ToLower(stem)
		g := groups[key]
		if g == nil {
			g = &plyGroup{base: stem, order: groupIdx}
			groupIdx++
			groups[key] = g
			groupKeys = append(groupKeys, key)
		}
		if g.paths[d] == "" {
			g.paths[d] = path
		}
		return key, d, true
	}

	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || isAborted() {
			return nil
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			name := d.Name()
			if name == "" || name[0] == '.' || strings.EqualFold(name, "node_modules") || strings.EqualFold(name, "__MACOSX") {
				return filepath.SkipDir
			}
			if !recursive {
				return filepath.SkipDir
			}
			if rel, e := filepath.Rel(root, path); e == nil && strings.Count(rel, string(filepath.Separator)) >= maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if len(files) >= maxFiles {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".rb", ".rbproj":
			files = append(files, path)
		case ".ply":
			if _, _, ok := pickGroup(path); ok {
				return nil
			}
			files = append(files, path)
		}
		return nil
	})

	// 排序，保证同目录下顺序稳定（按路径）。
	sort.Strings(files)
	sort.Slice(groupKeys, func(i, j int) bool {
		a, b := groups[groupKeys[i]], groups[groupKeys[j]]
		if a.base != b.base {
			return a.base < b.base
		}
		return groupKeys[i] < groupKeys[j]
	})

	total := len(files) + len(groupKeys)
	done(selectScanMsg{kind: selectMsgBegin, total: total})

	// v3.82：磁盘扫描缓存。未变化的文件直接复用上次解析结果，只解析新增/变化的文件。
	cachePath := selectScanCachePath()
	cache := loadSelectScanCache(cachePath)
	updates := map[string]selectScanCacheEntry{}

	cachedLookup := func(path, kind string) (selectScanCacheEntry, []byte, bool) {
		fi, err := os.Stat(path)
		if err != nil {
			return selectScanCacheEntry{}, nil, false
		}
		e, ok := cache[path]
		if !ok || e.Kind != kind || e.Size != fi.Size() || e.ModTime != fi.ModTime().UnixNano() {
			return selectScanCacheEntry{}, nil, false
		}
		cover, ok := readSelectScanCover(cachePath, e.Cover)
		if !ok {
			return selectScanCacheEntry{}, nil, false
		}
		return e, cover, true
	}
	storeEntry := func(path, kind string, s *selectSong) selectScanCacheEntry {
		e := selectScanCacheEntry{Kind: kind}
		if fi, err := os.Stat(path); err == nil {
			e.Size = fi.Size()
			e.ModTime = fi.ModTime().UnixNano()
		}
		if s == nil {
			e.Failed = true
		} else {
			e.Title, e.Artist, e.Bpm = s.Title, s.Artist, s.Bpm
			e.Levels, e.Has, e.Known, e.Genre = s.Levels, s.Has, s.Known, s.Genre
			if len(s.Cover) > 0 && isPNG(s.Cover) {
				name := selectScanCoverName(path, e.Size, e.ModTime)
				writeSelectScanCover(cachePath, name, s.Cover)
				e.Cover = name
			}
		}
		updates[path] = e
		return e
	}
	songFromEntry := func(path, kind string, e selectScanCacheEntry, cover []byte) *selectSong {
		s := &selectSong{
			Path: path, Kind: kind, Title: e.Title, Artist: e.Artist, Bpm: e.Bpm,
			Levels: e.Levels, Has: e.Has, Known: e.Known, Genre: e.Genre,
		}
		if len(cover) > 0 && isPNG(cover) {
			s.Cover = cover
		}
		switch kind {
		case "ply":
			s.curDiff = 2
			s.PlyPaths[2] = path
		default:
			s.curDiff = pickInitialDiff(s.Has)
		}
		return s
	}

	scanned, failed := 0, 0
	parseOne := func(path string) *selectSong {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".rb":
			p, err := rb.LoadRbPackage(data)
			if err != nil {
				return nil
			}
			s := &selectSong{Path: path, Kind: "rb", Title: p.Info.TitleStr(), Artist: p.Info.ArtistStr()}
			if s.Title == "" {
				s.Title = titleFromFile(path)
			}
			if s.Artist == "" {
				s.Artist = "unknown artist"
			}
			s.Levels, s.Known = selectLevelsFromInfo(p.Info.Levels)
			fbBpm := 0.0
			for i, d := range selectDiffs {
				if c := p.Charts[d]; c != nil && len(c.Notes) > 0 {
					s.Has[i] = true
					if s.Levels[i] <= 0 {
						s.Known[i] = false
					}
					if fbBpm <= 0 {
						fbBpm = c.Bpm
					}
				}
			}
			any := false
			for i := range s.Has {
				any = any || s.Has[i]
			}
			if !any {
				return nil
			}
			s.curDiff = pickInitialDiff(s.Has)
			s.Bpm = selectBPMFromInfo(p.Info, fbBpm)
			s.Genre = selectGenreFromMeta(s.Title, s.Artist)
			if isPNG(p.Cover) {
				s.Cover = append([]byte(nil), p.Cover...)
			}
			return s

		case ".rbproj":
			p, err := rb.LoadProjectFile(data)
			if err != nil {
				return nil
			}
			s := &selectSong{Path: path, Kind: "rbproj", Title: p.Meta.Info.TitleStr(), Artist: p.Meta.Info.ArtistStr()}
			if s.Title == "" {
				s.Title = titleFromFile(path)
			}
			if s.Artist == "" {
				s.Artist = "unknown artist"
			}
			s.Levels, s.Known = selectLevelsFromInfo(p.Meta.Info.Levels)
			fbBpm := 0.0
			for i, d := range selectDiffs {
				if c := p.Charts[d]; c != nil && len(c.Notes) > 0 {
					s.Has[i] = true
					if s.Levels[i] <= 0 {
						s.Known[i] = false
					}
					if fbBpm <= 0 && len(c.BpmEvents) > 0 {
						fbBpm = c.BpmEvents[0].Bpm
					}
				}
			}
			any := false
			for i := range s.Has {
				any = any || s.Has[i]
			}
			if !any {
				return nil
			}
			s.curDiff = pickInitialDiff(s.Has)
			s.Bpm = selectBPMFromInfo(p.Meta.Info, fbBpm)
			s.Genre = selectGenreFromMeta(s.Title, s.Artist)
			if isPNG(p.Meta.Cover) {
				s.Cover = append([]byte(nil), p.Meta.Cover...)
			}
			return s

		case ".ply":
			// 无 _b/_m/_h/_w 后缀的裸 .ply：当作单个 Hard 谱面歌曲（无音源、无封面）。
			c, err := rb.ParseRbff(data)
			if err != nil {
				return nil
			}
			s := &selectSong{Path: path, Kind: "ply", Title: titleFromFile(path), Artist: "unknown artist", curDiff: 2}
			s.Has[2] = true
			s.PlyPaths[2] = path
			s.Genre = selectGenreFromMeta(s.Title, s.Artist)
			if c.Bpm > 0 {
				s.Bpm = int(c.Bpm + 0.5)
			}
			return s
		}
		return nil
	}

	for _, path := range files {
		if isAborted() {
			break
		}
		scanned++
		kind := "rb"
		if ext := strings.ToLower(filepath.Ext(path)); ext == ".rbproj" {
			kind = "rbproj"
		} else if ext == ".ply" {
			kind = "ply"
		}
		if e, cover, ok := cachedLookup(path, kind); ok {
			if !e.Failed {
				emit(selectScanMsg{kind: selectMsgSong, song: songFromEntry(path, kind, e, cover), scanned: scanned})
			} else {
				failed++
			}
			continue
		}
		if selectScanParseHook != nil {
			selectScanParseHook(path)
		}
		s := parseOne(path)
		storeEntry(path, kind, s)
		if s != nil {
			emit(selectScanMsg{kind: selectMsgSong, song: s, scanned: scanned})
		} else {
			failed++
		}
	}

	for _, key := range groupKeys {
		if isAborted() {
			break
		}
		scanned++
		g := groups[key]
		s := &selectSong{Kind: "ply", Title: g.base, Artist: "unknown artist", PlyPaths: g.paths}
		s.Genre = selectGenreFromMeta(s.Title, s.Artist)
		fbBpm := 0.0
		for i := 0; i < 4; i++ {
			if g.paths[i] == "" {
				continue
			}
			path := g.paths[i]
			if e, _, ok := cachedLookup(path, "plypart"); ok {
				if e.Failed {
					continue
				}
				s.Has[i] = true
				s.PlyPaths[i] = path
				if fbBpm <= 0 && e.Bpm > 0 {
					fbBpm = float64(e.Bpm)
				}
				continue
			}
			if selectScanParseHook != nil {
				selectScanParseHook(path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				storeEntry(path, "plypart", nil)
				continue
			}
			c, err := rb.ParseRbff(data)
			if err != nil {
				storeEntry(path, "plypart", nil)
				continue
			}
			// 分难度 .ply 只需 BPM；缓存时复用 selectSong 承载 Bpm 字段。
			storeEntry(path, "plypart", &selectSong{Bpm: int(c.Bpm + 0.5)})
			s.Has[i] = true
			s.PlyPaths[i] = path
			if fbBpm <= 0 {
				fbBpm = c.Bpm
			}
		}
		if fbBpm > 0 {
			s.Bpm = int(fbBpm + 0.5)
		}
		any := false
		for _, ok := range s.Has {
			any = any || ok
		}
		if !any {
			failed++
			continue
		}
		s.curDiff = pickInitialDiff(s.Has)
		for i := 0; i < 4; i++ {
			if s.Has[i] {
				s.Path = s.PlyPaths[i]
				break
			}
		}
		emit(selectScanMsg{kind: selectMsgSong, song: s, scanned: scanned})
	}

	saveSelectScanCacheMerged(cachePath, updates)
	done(selectScanMsg{kind: selectMsgDone, total: total, scanned: scanned, failed: failed})
}
