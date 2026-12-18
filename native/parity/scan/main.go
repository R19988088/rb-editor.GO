// 扫描工具：遍历目录下 .rb，按“能否解密 / 加密方式”分类统计。
// 用法：go run ./parity/scan <dir>
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"rbeditor/internal/rb"
)

func be32(d []byte, o int) uint32 { return binary.BigEndian.Uint32(d[o:]) }

func looksKnown(b []byte) bool {
	if len(b) < 8 {
		return false
	}
	if string(b[:4]) == "RBFF" || string(b[:5]) == "<?xml" || string(b[4:8]) == "ftyp" || string(b[1:4]) == "PNG" {
		return true
	}
	return false
}

type result struct {
	name  string
	class string
	note  string
}

func classify(path string) result {
	data, err := os.ReadFile(path)
	if err != nil {
		return result{path, "read-error", err.Error()}
	}
	raw, err := rb.Unzip(data)
	if err != nil {
		return result{path, "not-zip", err.Error()}
	}
	names := append([]string{}, raw.Keys...)
	sort.Strings(names)
	var plain, env, k1, k2, unknown int
	chartFrom := ""
	for _, n := range names {
		blob, _ := raw.Get(n)
		if len(blob) < 16 {
			continue
		}
		a := be32(blob, len(blob)-8)
		b := be32(blob, len(blob)-4)
		okEnv := uint64(b) == uint64(len(blob)-8) && uint64(b) == ((uint64(a)+7)/8)*8
		if looksKnown(blob) {
			plain++
			continue
		}
		if !okEnv {
			unknown++
			continue
		}
		env++
		hit := ""
		if p, e := rb.DecryptEntry(blob, rb.K1); e == nil && looksKnown(p) {
			hit = "K1"
		} else if p, e := rb.DecryptEntry(blob, rb.K2); e == nil && looksKnown(p) {
			hit = "K2"
		}
		switch hit {
		case "K1":
			k1++
		case "K2":
			k2++
		default:
			unknown++
		}
		if strings.HasPrefix(n, "note_") && hit != "" {
			chartFrom = hit
		}
	}
	cls := ""
	switch {
	case k1+k2 > 0 && plain == 0 && unknown == 0:
		if k1 > 0 && k2 > 0 {
			cls = "mixed-K1K2"
		} else if k1 > 0 {
			cls = "K1"
		} else {
			cls = "K2"
		}
	case plain > 0 && k1+k2 == 0 && unknown == 0:
		cls = "plain"
	case plain > 0 && (k1+k2) > 0:
		cls = "mixed-plain-key"
	case env > 0 && k1+k2 == 0:
		cls = "unknown-key"
	case unknown > 0:
		cls = "unknown"
	default:
		cls = "other"
	}
	note := fmt.Sprintf("entries=%d plain=%d env=%d K1=%d K2=%d unk=%d chart=%s", len(names), plain, env, k1, k2, unknown, chartFrom)
	return result{path, cls, note}
}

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
	var failed []result
	for _, f := range files {
		r := classify(f)
		counts[r.class]++
		if r.class != "K1" && r.class != "K2" {
			failed = append(failed, r)
		}
	}
	fmt.Printf("total=%d\n", len(files))
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-16s %d\n", k, counts[k])
	}
	fmt.Println("---- 非 K1/K2 清单 ----")
	for _, r := range failed {
		rel, _ := filepath.Rel(root, r.name)
		fmt.Printf("  [%s] %s\n        %s\n", r.class, rel, r.note)
	}
}
