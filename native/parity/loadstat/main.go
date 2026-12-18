// 批量统计：遍历目录下 .rb，统计 LoadRbPackage 的成功/失败原因。
// 用法：go run ./parity/loadstat <dir>
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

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
	counts := map[string]int{}
	keyCounts := map[string]int{}
	notesTotal := 0
	var fails []string
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			counts["读文件失败"]++
			continue
		}
		pkg, err := rb.LoadRbPackage(data)
		if err != nil {
			reason := err.Error()
			counts[reason]++
			fails = append(fails, fmt.Sprintf("%s | %s", filepath.Base(f), reason))
			continue
		}
		label := pkg.KeyName
		if label == "" {
			label = "明文"
		}
		keyCounts[label]++
		n := 0
		for _, c := range pkg.Charts {
			n += len(c.Notes)
		}
		if n == 0 {
			counts["解析成功但 0 音符"]++
			fails = append(fails, fmt.Sprintf("%s | 0 音符", filepath.Base(f)))
			continue
		}
		notesTotal += n
	}
	fmt.Printf("total=%d 成功=%d 失败=%d 音符合计=%d\n", len(files), len(files)-len(fails), len(fails), notesTotal)
	fmt.Println("按 key 分布：")
	ks := make([]string, 0, len(keyCounts))
	for k := range keyCounts {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		fmt.Printf("  %-6s %d\n", k, keyCounts[k])
	}
	if len(counts) > 0 {
		fmt.Println("失败原因：")
		cs := make([]string, 0, len(counts))
		for k := range counts {
			cs = append(cs, k)
		}
		sort.Slice(cs, func(i, j int) bool { return counts[cs[i]] > counts[cs[j]] })
		for _, k := range cs {
			fmt.Printf("  %4d  %s\n", counts[k], k)
		}
	}
	for i, f := range fails {
		if i >= 15 {
			fmt.Printf("  ... 其余 %d 条省略\n", len(fails)-i)
			break
		}
		fmt.Println("  -", f)
	}
}
