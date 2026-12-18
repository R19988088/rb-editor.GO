// 把 .rb 包内的条目解出来写到目录，便于用脚本分析布局。
// 用法：go run ./parity/rbdump <rb 文件> <输出目录>
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"rbeditor/internal/rb"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("用法: rbdump <rb> <outdir>")
		return
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println("读取失败:", err)
		return
	}
	pkg, err := rb.LoadRbPackage(data)
	if err != nil {
		fmt.Println("解包失败:", err)
		return
	}
	out := os.Args[2]
	if err := os.MkdirAll(out, 0755); err != nil {
		fmt.Println("建目录失败:", err)
		return
	}
	for _, name := range pkg.EntryNames {
		if b, ok := pkg.Raw.Get(name); ok {
			p := filepath.Join(out, name+".bin")
			if err := os.WriteFile(p, b, 0644); err != nil {
				fmt.Println("写出失败:", p, err)
				continue
			}
			fmt.Printf("%-14s %d 字节 -> %s\n", name, len(b), p)
		}
	}
}