// 打印 .rb 包内 RBFF 谱面头（兼容 zip 容器），用于比对不同 version 的布局。
// 用法：go run ./parity/rbffhdr <目录或文件...>
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"rbeditor/internal/rb"
)

func dump(path string, data []byte) {
	base := filepath.Base(path)
	pkg, err := rb.LoadRbPackage(data)
	if err != nil {
		fmt.Printf("%-46s 包解析失败: %v\n", base, err)
		return
	}
	fmt.Printf("%s  (key=%q plain=%v)\n", base, pkg.KeyName, pkg.Plain)
	for _, name := range []string{"note_bas", "note_med", "note_har"} {
		chart, ok := pkg.Raw.Get(name)
		if !ok || len(chart) < 44 || string(chart[:4]) != "RBFF" {
			fmt.Printf("  %-9s 缺失/非 RBFF\n", name)
			continue
		}
		v := binary.LittleEndian.Uint32(chart[4:])
		n := 48
		if len(chart) < n {
			n = len(chart)
		}
		fmt.Printf("  %-9s ver=%d len=%d head=%x\n", name, v, len(chart), chart[:n])
		fmt.Printf("            bpm@16=%v end@20=%d u16@24=%d @26=%d @28=%d @30=%d i32@32=%d i32@36=%d i32@40=%d i32@44=%d\n",
			math.Float32frombits(binary.LittleEndian.Uint32(chart[16:])),
			int32(binary.LittleEndian.Uint32(chart[20:])),
			binary.LittleEndian.Uint16(chart[24:]),
			binary.LittleEndian.Uint16(chart[26:]),
			binary.LittleEndian.Uint16(chart[28:]),
			binary.LittleEndian.Uint16(chart[30:]),
			int32(binary.LittleEndian.Uint32(chart[32:])),
			int32(binary.LittleEndian.Uint32(chart[36:])),
			int32(binary.LittleEndian.Uint32(chart[40:])),
			int32(binary.LittleEndian.Uint32(chart[44:])))
	}
	bc, mc, hc := 0, 0, 0
	if ch := pkg.Charts["Basic"]; ch != nil {
		bc = len(ch.Notes)
	}
	if ch := pkg.Charts["Medium"]; ch != nil {
		mc = len(ch.Notes)
	}
	if ch := pkg.Charts["Hard"]; ch != nil {
		hc = len(ch.Notes)
	}
	fmt.Printf("  解析结果: basic=%d medium=%d hard=%d\n", bc, mc, hc)
}

func main() {
	var files []string
	for _, a := range os.Args[1:] {
		info, err := os.Stat(a)
		if err != nil {
			continue
		}
		if info.IsDir() {
			filepath.Walk(a, func(p string, fi os.FileInfo, err error) error {
				if err == nil && !fi.IsDir() && strings.EqualFold(filepath.Ext(p), ".rb") {
					files = append(files, p)
				}
				return nil
			})
		} else {
			files = append(files, a)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		dump(f, data)
	}
}
