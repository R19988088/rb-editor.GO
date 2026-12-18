// 逐包体检：打印曲名 / BPM / 三难度音符数 / 音频字节数，用于定位“无法解析”的具体文件。
// 用法：go run ./parity/pkgdiff <dir>
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

func main() {
	root := os.Args[1]
	var files []string
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && strings.EqualFold(filepath.Ext(p), ".rb") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	bad := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Printf("READFAIL %s %v\n", filepath.Base(f), err)
			bad++
			continue
		}
		p, err := rb.LoadRbPackage(data)
		if err != nil {
			fmt.Printf("FAIL     %-46s %v\n", filepath.Base(f), err)
			bad++
			continue
		}
		n := func(d chart.Difficulty) int {
			if c := p.Charts[d]; c != nil {
				return len(c.Notes)
			}
			return -1
		}
		title := rb.Str(p.Info.Title)
		if title == "" {
			title = "（无曲名）"
		}
		fmt.Printf("OK       %-46s bpm=%-6v bas=%-5d med=%-5d har=%-5d bgm=%d cover=%d  %s\n",
			filepath.Base(f), p.Info.BpmMax, n(chart.Basic), n(chart.Medium), n(chart.Hard),
			len(p.Bgm), len(p.Cover), title)
	}
	fmt.Printf("—— 共 %d 个，失败 %d ——\n", len(files), bad)
}