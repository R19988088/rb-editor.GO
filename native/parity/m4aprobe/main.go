// 检查谱包内 bgm 的编码参数（一次性调查脚本，走 rb.LoadRbPackage 以便解密）。
// 用法：go run ./parity/m4aprobe <file.rb>
package main

import (
	"encoding/binary"
	"fmt"
	"os"

	"rbeditor/internal/rb"
)

func walk(b []byte, depth int) {
	for off := 0; off+8 <= len(b); {
		size := int(binary.BigEndian.Uint32(b[off:]))
		typ := string(b[off+4 : off+8])
		if size < 8 || off+size > len(b) {
			fmt.Printf("%*s[bad atom %q size=%d off=%d len=%d]\n", depth*2, "", typ, size, off, len(b))
			return
		}
		switch typ {
		case "moov", "trak", "mdia", "minf", "stbl", "udta":
			fmt.Printf("%*s%s size=%d\n", depth*2, "", typ, size)
			walk(b[off+8:off+size], depth+1)
		case "stsd":
			fmt.Printf("%*s%s size=%d\n", depth*2, "", typ, size)
			walk(b[off+16:off+size], depth+1)
		case "mp4a", "samr", "sawb", "enca":
			fmt.Printf("%*s  audio sample entry %s size=%d\n", depth*2, "", typ, size)
			walk(b[off+8+28:off+size], depth+1)
		case "esds":
			fmt.Printf("%*s  esds raw=%x\n", depth*2, "", b[off+8:off+size])
		case "mdat":
			fmt.Printf("%*s%s size=%d\n", depth*2, "", typ, size)
		case "stts", "stsc", "stsz", "stco", "stss", "ftyp", "mvhd", "tkhd", "mdhd", "hdlr", "smhd", "dinf", "meta", "Xtra":
			fmt.Printf("%*s%s size=%d\n", depth*2, "", typ, size)
		default:
			fmt.Printf("%*s%s size=%d\n", depth*2, "", typ, size)
		}
		off += size
	}
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	pkg, err := rb.LoadRbPackage(data)
	if err != nil {
		panic(err)
	}
	b := pkg.Bgm
	fmt.Printf("bgm len=%d head=%x\n", len(b), b[:min(32, len(b))])
	walk(b, 0)
	// mdat 前 32 字节
	for off := 0; off+8 <= len(b); {
		size := int(binary.BigEndian.Uint32(b[off:]))
		typ := string(b[off+4 : off+8])
		if size < 8 || off+size > len(b) {
			return
		}
		if typ == "mdat" {
			end := min(off+8+32, len(b))
			fmt.Printf("mdat payload head=%x\n", b[off+8:end])
			return
		}
		off += size
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}