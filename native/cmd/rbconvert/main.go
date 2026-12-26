// rbconvert 把 ReflecBeat 悠久（6 代）素材目录里的官方 .ply 谱面 + 音频 + 封面 + catalog 元数据
// 转换成 RBEditor / 曲库通用的 .rb 歌曲包（含 Basic/Medium/Hard 以及 Special 白难谱面）。
//
// 用法（在 native 目录）：
//
//	go run ./cmd/rbconvert -assets "E:\000 app\RB_悠久\assets" -out "E:\下载\动感弹珠 rb 谱面\悠久Special"
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

type catalogSong struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Artist  string         `json:"artist"`
	BPM     int            `json:"bpm"`
	Genre   string         `json:"genre"`
	Levels  map[string]int `json:"levels"`
	Jacket  string         `json:"jacket"`
	Preview string         `json:"preview"`
	Music   string         `json:"music"`
}

func diffForSuffix(base string) int {
	lb := strings.ToLower(base)
	for _, suf := range []struct {
		s string
		d int
	}{{"_wh", 3}, {"_w", 3}, {"_s", 3}, {"_b", 0}, {"_m", 1}, {"_h", 2}} {
		if strings.HasSuffix(lb, suf.s) && len(base) > len(suf.s) {
			return suf.d
		}
	}
	return -1
}

func sanitizeName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		s = "untitled"
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			b.WriteRune('_')
		default:
			if r < 0x20 || unicode.IsControl(r) {
				b.WriteRune('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	out := strings.TrimRight(b.String(), ". ")
	if out == "" {
		out = "untitled"
	}
	return out
}

func encodeGameAudio(path string) ([]byte, *audio.DecodedAudio, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	dec, err := audio.DecodeAudio(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("解码 %s: %w", filepath.Base(path), err)
	}
	out, err := audio.EncodeGameM4A(dec)
	if err != nil {
		return nil, nil, fmt.Errorf("编码 %s: %w", filepath.Base(path), err)
	}
	return out, dec, nil
}

func main() {
	assets := flag.String("assets", `E:\000 app\RB_悠久\assets`, "悠久素材目录（含 catalog.json / charts / jackets / audio）")
	outDir := flag.String("out", `E:\下载\动感弹珠 rb 谱面\悠久Special`, "输出 .rb 目录")
	only := flag.String("only", "", "只转换指定 id（多个用逗号分隔，留空=全部）")
	flag.Parse()

	catRaw, err := os.ReadFile(filepath.Join(*assets, "catalog.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取 catalog.json 失败:", err)
		os.Exit(1)
	}
	var songs []catalogSong
	if err := json.Unmarshal(catRaw, &songs); err != nil {
		fmt.Fprintln(os.Stderr, "解析 catalog.json 失败:", err)
		os.Exit(1)
	}

	// 收集 charts/<id>_*_{b,m,h,w,wh,s}.ply
	byID := map[string][4]string{}
	entries, err := os.ReadDir(filepath.Join(*assets, "charts"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取 charts 失败:", err)
		os.Exit(1)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".ply") {
			continue
		}
		name := e.Name()
		i := strings.Index(name, "_")
		if i <= 0 {
			continue
		}
		id := name[:i]
		base := strings.TrimSuffix(name, filepath.Ext(name))
		d := diffForSuffix(base)
		if d < 0 {
			continue
		}
		p := byID[id]
		if p[d] == "" {
			p[d] = filepath.Join(*assets, "charts", name)
			byID[id] = p
		}
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "创建输出目录失败:", err)
		os.Exit(1)
	}

	want := map[string]bool{}
	for _, s := range strings.Split(*only, ",") {
		if s = strings.TrimSpace(s); s != "" {
			want[s] = true
		}
	}

	sort.SliceStable(songs, func(i, j int) bool { return songs[i].ID < songs[j].ID })
	converted, withSpecial, skipped := 0, 0, 0
	for idx, so := range songs {
		if len(want) > 0 && !want[so.ID] {
			continue
		}
		paths := byID[so.ID]
		if paths[0] == "" && paths[1] == "" && paths[2] == "" && paths[3] == "" {
			fmt.Printf("跳过 %s %s：无谱面文件\n", so.ID, so.Title)
			skipped++
			continue
		}
		if _, err := os.Stat(filepath.Join(*assets, so.Music)); err != nil {
			fmt.Printf("跳过 %s %s：缺少音频 %s\n", so.ID, so.Title, so.Music)
			skipped++
			continue
		}

		charts := map[chart.Difficulty]*chart.ChartData{}
		srcCounts := map[chart.Difficulty]int{}
		for d := 0; d < 4; d++ {
			p := paths[d]
			if p == "" {
				continue
			}
			data, err := os.ReadFile(p)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s 读取 %s 失败: %v\n", so.ID, filepath.Base(p), err)
				os.Exit(1)
			}
			rc, err := rb.ParseRbff(data)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s 解析 %s 失败: %v\n", so.ID, filepath.Base(p), err)
				os.Exit(1)
			}
			cd := rb.ChartDataFromRb(rc, 1)
			charts[selectDiff(d)] = cd
			srcCounts[selectDiff(d)] = len(cd.Notes)
		}

		// 音频（音乐 + 试听）统一转成游戏兼容的 M4A（AAC-LC 44.1kHz 立体声 384kbps）。
		bgm, bgmDec, err := encodeGameAudio(filepath.Join(*assets, so.Music))
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s 音频转换失败: %v\n", so.ID, err)
			os.Exit(1)
		}
		raw := rb.NewOrderedBytes()
		if so.Preview != "" {
			if _, err := os.Stat(filepath.Join(*assets, so.Preview)); err == nil {
				pre, _, err := encodeGameAudio(filepath.Join(*assets, so.Preview))
				if err != nil {
					fmt.Fprintf(os.Stderr, "%s 预览音频转换失败: %v\n", so.ID, err)
					os.Exit(1)
				}
				raw.Set("pre", pre)
			}
		}

		var cover []byte
		if so.Jacket != "" {
			if c, err := os.ReadFile(filepath.Join(*assets, so.Jacket)); err == nil {
				cover = c
			}
		}

		title, artist := so.Title, so.Artist
		if title == "" {
			title = so.ID
		}
		if artist == "" {
			artist = "unknown artist"
		}
		idNum := float64(idx + 1)
		specialLevel := float64(so.Levels["wh"])
		if charts[chart.Special] == nil {
			specialLevel = 0 // 没有 _w.ply 的歌曲不写白难等级，避免目录出现有等级却无谱面的 SPECIAL
		}
		lv := &rb.Levels{
			Basic:   float64(so.Levels["b"]),
			Medium:  float64(so.Levels["m"]),
			Hard:    float64(so.Levels["h"]),
			Special: specialLevel,
		}
		info := rb.Info{ID: &idNum, Title: &title, Artist: &artist, Levels: lv}
		pkg, err := rb.ExportPackage(rb.ExportOptions{
			Raw:        raw,
			Audio:      bgm,
			Meta:       rb.ProjectMeta{Info: info, Cover: cover},
			Charts:     charts,
			DurationMs: bgmDec.Duration() * 1000,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s 打包失败: %v\n", so.ID, err)
			os.Exit(1)
		}

		// 写盘前回读校验：四难度数量、Special/SwitchLong 音符数量、音频可解码、封面为 PNG。
		back, err := rb.LoadRbPackage(pkg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s 回读校验失败: %v\n", so.ID, err)
			os.Exit(1)
		}
		for d, wantN := range srcCounts {
			c := back.Charts[d]
			if c == nil || len(c.Notes) != wantN {
				fmt.Fprintf(os.Stderr, "%s 回读 %s 音符数不符（got %d want %d）\n", so.ID, d, notesLen(c), wantN)
				os.Exit(1)
			}
		}
		if back.Info.TitleStr() != title || back.Info.ArtistStr() != artist {
			fmt.Fprintf(os.Stderr, "%s 回读元数据不符: %q / %q\n", so.ID, back.Info.TitleStr(), back.Info.ArtistStr())
			os.Exit(1)
		}
		if len(back.Bgm) == 0 || audio.GameAudioIssue(back.Bgm) != "" {
			fmt.Fprintf(os.Stderr, "%s 回读音频不合规: %s\n", so.ID, audio.GameAudioIssue(back.Bgm))
			os.Exit(1)
		}
		if len(back.Cover) == 0 {
			fmt.Fprintf(os.Stderr, "%s 回读缺少封面\n", so.ID)
			os.Exit(1)
		}

		name := sanitizeName(title) + ".rb"
		dst := filepath.Join(*outDir, name)
		if err := os.WriteFile(dst, pkg, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "%s 写入 %s 失败: %v\n", so.ID, dst, err)
			os.Exit(1)
		}
		sp := back.Charts[chart.Special]
		spN, spSwitch := 0, 0
		if sp != nil {
			spN = len(sp.Notes)
			for _, n := range sp.Notes {
				if n.Type == 4 {
					spSwitch++
				}
			}
			withSpecial++
		}
		converted++
		fmt.Printf("✓ %s %s → %s（B %.0f / M %.0f / H %.0f / WH %d，Special %d 音含 SwitchLong %d，%.2f MB）\n",
			so.ID, title, name, lv.Basic, lv.Medium, lv.Hard, int(lv.Special), spN, spSwitch, float64(len(pkg))/1024/1024)
	}
	fmt.Printf("完成：%d 首（含 Special %d 首，跳过 %d 首）→ %s\n", converted, withSpecial, skipped, *outDir)
}

func selectDiff(d int) chart.Difficulty {
	switch d {
	case 0:
		return chart.Basic
	case 1:
		return chart.Medium
	case 2:
		return chart.Hard
	default:
		return chart.Special
	}
}

func notesLen(c *rb.RbChart) int {
	if c == nil {
		return 0
	}
	return len(c.Notes)
}