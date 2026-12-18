// 抽样统计：明文包的 bgm 能否被 Go 解码器解出 PCM。
// 用法：go run ./parity/audioscan <dir> [limit]
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"rbeditor/internal/audio"
	"rbeditor/internal/rb"
)

func main() {
	root := os.Args[1]
	limit := 20
	if len(os.Args) > 2 {
		limit, _ = strconv.Atoi(os.Args[2])
	}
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
	ok, fail, skip := 0, 0, 0
	var fails []string
	checked := 0
	for _, f := range files {
		if checked >= limit {
			break
		}
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		pkg, err := rb.LoadRbPackage(data)
		if err != nil || len(pkg.Bgm) == 0 {
			skip++
			continue
		}
		checked++
		start := time.Now()
		dec, err := audio.DecodeAudio(pkg.Bgm)
		if err != nil {
			fail++
			fails = append(fails, filepath.Base(f)+" | "+err.Error())
			continue
		}
		ok++
		if checked <= 5 {
			fmt.Printf("OK  %-40s %d Hz %d ch %.2fs (%v)\n", filepath.Base(f), dec.SampleRate, len(dec.Channels), dec.Duration(), time.Since(start).Round(time.Millisecond))
		}
	}
	fmt.Printf("抽样 %d 个：解码成功 %d，失败 %d，跳过 %d\n", checked, ok, fail, skip)
	for i, f := range fails {
		if i >= 8 {
			break
		}
		fmt.Println("  -", f)
	}
}