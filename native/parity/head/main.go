// 分析 “=RBHOT=” 头条目的编码方式：base64 → ? → 明文
// 用法：go run ./parity/head <file.rb> <entry>
package main

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"rbeditor/internal/rb"
)

func tryInflate(name string, b []byte) {
	if r, err := zlib.NewReader(bytes.NewReader(b)); err == nil {
		if d, err2 := io.ReadAll(r); err2 == nil {
			fmt.Printf("  %s zlib OK -> %d bytes head=%x\n", name, len(d), d[:min(16, len(d))])
			return
		}
	}
	if r, err := gzip.NewReader(bytes.NewReader(b)); err == nil {
		if d, err2 := io.ReadAll(r); err2 == nil {
			fmt.Printf("  %s gzip OK -> %d bytes head=%x\n", name, len(d), d[:min(16, len(d))])
			return
		}
	}
	if r := flate.NewReader(bytes.NewReader(b)); r != nil {
		if d, err2 := io.ReadAll(r); err2 == nil && len(d) > 0 {
			fmt.Printf("  %s rawflate OK -> %d bytes head=%x\n", name, len(d), d[:min(16, len(d))])
			return
		}
	}
	fmt.Printf("  %s 不是 zlib/gzip/flate\n", name)
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	entry := os.Args[2]
	raw, err := rb.Unzip(data)
	if err != nil {
		panic(err)
	}
	blob, ok := raw.Get(entry)
	if !ok {
		panic("entry not found: " + entry)
	}
	fmt.Printf("entry=%s len=%d\n", entry, len(blob))
	fmt.Printf("head32=%x\n", blob[:min(32, len(blob))])
	fmt.Printf("ascii head=%q\n", string(blob[:min(40, len(blob))]))

	// 找 base64 起点：跳过 "=RBHOT=" + 变长头（到第一个 base64 字符）
	start := 0
	for i := 0; i < len(blob); i++ {
		c := blob[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/' {
			// 连续 8 个 base64 字符才算起点
			ok := true
			for j := i; j < i+8 && j < len(blob); j++ {
				d := blob[j]
				if !((d >= 'A' && d <= 'Z') || (d >= 'a' && d <= 'z') || (d >= '0' && d <= '9') || d == '+' || d == '/' || d == '=') {
					ok = false
					break
				}
			}
			if ok {
				start = i
				break
			}
		}
	}
	fmt.Printf("b64 start=%d prefix=%x\n", start, blob[:start])
	dec, err := base64.StdEncoding.DecodeString(string(blob[start:]))
	if err != nil {
		dec, err = base64.RawStdEncoding.DecodeString(string(blob[start:]))
	}
	if err != nil {
		fmt.Printf("base64 解码失败: %v\n", err)
		return
	}
	fmt.Printf("b64 decoded len=%d head=%x\n", len(dec), dec[:min(32, len(dec))])
	fmt.Printf("  ascii=%q\n", string(dec[:min(40, len(dec))]))
	tryInflate("decoded", dec)
	for _, k := range rb.KEYS {
		if p, e := rb.DecryptEntry(dec, k.Key); e == nil {
			fmt.Printf("  %s envelope 解密 OK -> %d bytes head=%x\n", k.Name, len(p), p[:min(16, len(p))])
		}
	}
	// 也尝试按 u32 头（BE）的可能长度字段
	if len(dec) > 8 {
		fmt.Printf("  first u32be=%d last two u32be=%d,%d (len=%d)\n", binary.BigEndian.Uint32(dec), binary.BigEndian.Uint32(dec[len(dec)-8:]), binary.BigEndian.Uint32(dec[len(dec)-4:]), len(dec))
	}
}
