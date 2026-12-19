// Package assets 内嵌原生版使用的图片素材（与网页版 web/assets 同源的 PNG）。
package assets

import (
	"embed"
	"io/fs"
)

//go:embed parts/*.png topslot.png cover.png colette/*.png gm/*.png
var files embed.FS

// Read 读取内嵌素材，name 形如 "parts/note_red.png" 或 "topslot.png"。
func Read(name string) ([]byte, error) {
	return fs.ReadFile(files, name)
}

// Names 返回全部内嵌素材路径。
func Names() []string {
	var out []string
	_ = fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, path)
		}
		return nil
	})
	return out
}
