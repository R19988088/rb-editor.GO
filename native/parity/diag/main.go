// 诊断工具：打印 .rb 包的条目结构，并尝试用已知 key 解密 note_* / info 看首字节。
// 用法：go run ./parity/diag <file.rb> [more.rb ...]
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"rbeditor/internal/rb"
)

func be32(d []byte, o int) uint32 { return binary.BigEndian.Uint32(d[o:]) }

func magic(b []byte) string {
	if len(b) >= 4 && string(b[:4]) == "RBFF" {
		return "RBFF v" + fmt.Sprint(binary.LittleEndian.Uint32(b[4:8]))
	}
	if len(b) >= 5 && string(b[:5]) == "<?xml" {
		return "XML/plist"
	}
	if len(b) >= 8 && string(b[4:8]) == "ftyp" {
		return "M4A/AAC"
	}
	if len(b) >= 8 && string(b[1:4]) == "PNG" {
		return "PNG"
	}
	if len(b) >= 4 && b[0] == 0x50 && b[1] == 0x4b {
		return "ZIP"
	}
	p := pad(b)
	return fmt.Sprintf("raw %02x%02x%02x%02x", p[0], p[1], p[2], p[3])
}

func pad(b []byte) []byte {
	out := make([]byte, 4)
	copy(out, b)
	return out
}

func main() {
	for _, path := range os.Args[1:] {
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Printf("== %s\n   read error: %v\n", path, err)
			continue
		}
		fmt.Printf("== %s (%d bytes)\n", filepath.Base(path), len(data))
		raw, err := rb.Unzip(data)
		if err != nil {
			fmt.Printf("   unzip error: %v\n", err)
			continue
		}
		names := append([]string{}, raw.Keys...)
		sort.Strings(names)
		fmt.Printf("   entries(%d): %v\n", len(names), names)
		for _, n := range names {
			blob, _ := raw.Get(n)
			if len(blob) < 16 {
				fmt.Printf("   %-12s len=%d (too short)\n", n, len(blob))
				continue
			}
			a := be32(blob, len(blob)-8)
			b := be32(blob, len(blob)-4)
			okEnv := uint64(b) == uint64(len(blob)-8) && uint64(b) == ((uint64(a)+7)/8)*8
			line := fmt.Sprintf("   %-12s len=%-8d env=%v plain=%s head=%x tail=%x", n, len(blob), okEnv, magic(blob), blob[:min(16, len(blob))], blob[len(blob)-min(16, len(blob)):])
			for _, k := range rb.KEYS {
				plain, err := rb.DecryptEntry(blob, k.Key)
				if err != nil {
					line += fmt.Sprintf(" | %s: ERR %v", k.Name, err)
					continue
				}
				line += fmt.Sprintf(" | %s: %s", k.Name, magic(plain))
			}
			fmt.Println(line)
		}
	}
}
