//go:build windows

package render

import (
	"runtime"
	"unsafe"

	"rbeditor/internal/assets"
	"rbeditor/internal/win32"
)

// v3.72：悠久 UI 两款动态字体（内嵌 TTF → DirectWrite 私有字体集合，绝不转烘焙贴图）。
//
// 字体族名直接沿用 TTF name 表的英文族名，DirectWrite 私有集合里的 GetFamilyNames 即按此匹配：
//   - WenYuan Serif SC（文渊宋体 Bold）：标题 / 曲名 / 难度 / 面板正文等宋体风格文字；
//   - JiangChengYuanTi（江城圆体 500W）：底栏按钮 / 提示 / 状态等圆体风格文字。
const (
	FontWenYuan    = "WenYuan Serif SC"
	FontJiangCheng = "JiangChengYuanTi"
)

type embeddedFontSpec struct {
	asset   string
	aliases []string // 映射到同一套集合的全部族名（英文名 + 中文名）
}

var embeddedFontSpecs = []embeddedFontSpec{
	{
		asset:   "WenYuanSerifSC-Bold.ttf",
		aliases: []string{FontWenYuan, "文渊宋体"},
	},
	{
		asset:   "JiangChengYuanTi-500W.ttf",
		aliases: []string{FontJiangCheng, "江城圆体"},
	},
}

// loadEmbeddedFonts 通过 IDWriteFactory5 的内存字体加载器创建私有字体集合。
// 任一步失败都只是回到系统字体回退，不影响原有界面；成功则把集合写入 r.fontCollections。
func (r *Renderer) loadEmbeddedFonts() {
	if r == nil || r.dwrite == 0 || !r.dwrite5 {
		return
	}
	var loader uintptr
	hr := win32.ComMethod(r.dwrite, dwCreateInMemoryFontFileLoader, uintptr(unsafe.Pointer(&loader)))
	if win32.ComFailed(hr) || loader == 0 {
		return
	}
	// 先注册加载器，再创建内存字体引用（MS 推荐顺序）。
	win32.ComMethod(r.dwrite, dwRegisterFontFileLoader, loader)
	r.fontLoader = loader
	if r.fontCollections == nil {
		r.fontCollections = make(map[string]uintptr, len(embeddedFontSpecs)*2)
	}

	for _, spec := range embeddedFontSpecs {
		data, err := assets.ReadFont(spec.asset)
		if err != nil || len(data) == 0 {
			continue
		}
		var file uintptr
		hr = win32.ComMethod(loader, imLoaderCreateFileRef,
			r.dwrite,
			uintptr(unsafe.Pointer(&data[0])),
			uintptr(len(data)),
			0, // ownerObject = nil → 加载器内部复制数据，调用返回后 data 可回收
			uintptr(unsafe.Pointer(&file)),
		)
		runtime.KeepAlive(data)
		if win32.ComFailed(hr) || file == 0 {
			continue
		}
		var builder uintptr
		hr = win32.ComMethod(r.dwrite, dwCreateFontSetBuilder5, uintptr(unsafe.Pointer(&builder)))
		if win32.ComFailed(hr) || builder == 0 {
			win32.ComRelease(&file)
			continue
		}
		hr = win32.ComMethod(builder, fsb1AddFontFile, file)
		if win32.ComFailed(hr) {
			win32.ComRelease(&builder)
			win32.ComRelease(&file)
			continue
		}
		var fontSet uintptr
		hr = win32.ComMethod(builder, fsbCreateFontSet, uintptr(unsafe.Pointer(&fontSet)))
		win32.ComRelease(&builder)
		if win32.ComFailed(hr) || fontSet == 0 {
			win32.ComRelease(&file)
			continue
		}
		var coll uintptr
		hr = win32.ComMethod(r.dwrite, dwCreateFontCollectionFromFontSet, fontSet, uintptr(unsafe.Pointer(&coll)))
		win32.ComRelease(&fontSet)
		if win32.ComFailed(hr) || coll == 0 {
			win32.ComRelease(&file)
			continue
		}
		r.fontFiles = append(r.fontFiles, file)
		for _, alias := range spec.aliases {
			r.fontCollections[alias] = coll
		}
	}
}

// applyCustomFont 把已经创建好的 IDWriteTextLayout 的整段文本切到私有字体集合 + 指定族名。
// CreateTextFormat 本身只能绑定系统字体集合，因此做法是：format 先用系统族占位，布局建好后再
// 用 IDWriteTextLayout::SetFontCollection / SetFontFamilyName 覆盖整段（对齐/字号等仍继承 format）。
func (r *Renderer) applyCustomFont(layout uintptr, family string, count int) {
	if r == nil || layout == 0 || family == "" || count <= 0 || len(r.fontCollections) == 0 {
		return
	}
	coll := r.fontCollections[family]
	if coll == 0 {
		return
	}
	textRange := uintptr(uint64(count) << 32) // DWRITE_TEXT_RANGE{startPosition:0, length:count}
	win32.ComMethod(layout, tlSetFontCollection, coll, textRange)
	fam := win32.UTF16(family)
	win32.ComMethod(layout, tlSetFontFamilyName, uintptr(unsafe.Pointer(fam)), textRange)
	runtime.KeepAlive(fam)
}

// HasCustomFont 报告某族名的内嵌私有字体集合是否已成功载入（测试/诊断用）。
func (r *Renderer) HasCustomFont(family string) bool {
	if r == nil {
		return false
	}
	return r.fontCollections[family] != 0
}

// releaseFonts 在 Close 时释放集合与字体文件引用，并注销加载器。
func (r *Renderer) releaseFonts() {
	seen := make(map[uintptr]bool)
	for _, coll := range r.fontCollections {
		if coll != 0 && !seen[coll] {
			seen[coll] = true
			c := coll
			win32.ComRelease(&c)
		}
	}
	r.fontCollections = nil
	for i := range r.fontFiles {
		win32.ComRelease(&r.fontFiles[i])
	}
	r.fontFiles = nil
	if r.dwrite != 0 && r.fontLoader != 0 {
		win32.ComMethod(r.dwrite, dwUnregisterFontFileLoader, r.fontLoader)
	}
	if r.fontLoader != 0 {
		l := r.fontLoader
		win32.ComRelease(&l)
		r.fontLoader = 0
	}
}
