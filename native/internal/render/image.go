//go:build windows

package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"rbeditor/internal/win32"
)

type imageData struct {
	w, h   int
	pixels []byte // 预乘 BGRA（DXGI_FORMAT_B8G8R8A8_UNORM + PREMULTIPLIED）
}

// AddImage 解码 PNG/JPEG 并登记为命名图片（GPU 位图在首次绘制时惰性创建）。
func (r *Renderer) AddImage(name string, data []byte) error {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("解码图片 %s 失败: %w", name, err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return fmt.Errorf("图片 %s 尺寸无效", name)
	}
	px := make([]byte, w*h*4)
	switch src := img.(type) {
	case *image.NRGBA:
		for y := 0; y < h; y++ {
			row := src.Pix[y*src.Stride:]
			dst := px[y*w*4:]
			for x := 0; x < w; x++ {
				a := uint32(row[x*4+3])
				dst[x*4+0] = uint8((uint32(row[x*4+2])*a + 127) / 255) // B
				dst[x*4+1] = uint8((uint32(row[x*4+1])*a + 127) / 255) // G
				dst[x*4+2] = uint8((uint32(row[x*4+0])*a + 127) / 255) // R
				dst[x*4+3] = uint8(a)
			}
		}
	case *image.RGBA:
		for y := 0; y < h; y++ {
			row := src.Pix[y*src.Stride:]
			dst := px[y*w*4:]
			for x := 0; x < w; x++ {
				dst[x*4+0] = row[x*4+2]
				dst[x*4+1] = row[x*4+1]
				dst[x*4+2] = row[x*4+0]
				dst[x*4+3] = row[x*4+3]
			}
		}
	default:
		for y := 0; y < h; y++ {
			dst := px[y*w*4:]
			for x := 0; x < w; x++ {
				c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				a := uint32(c.A)
				dst[x*4+0] = uint8((uint32(c.B)*a + 127) / 255)
				dst[x*4+1] = uint8((uint32(c.G)*a + 127) / 255)
				dst[x*4+2] = uint8((uint32(c.R)*a + 127) / 255)
				dst[x*4+3] = uint8(a)
			}
		}
	}
	r.dropDerived(name)
	r.images[name] = &imageData{w: w, h: h, pixels: px}
	return nil
}

// dropDerived 释放某个源图片派生的位图/mip 缓存（名称形如 name@28）。
func (r *Renderer) dropDerived(name string) {
	prefix := name + "@"
	for k, b := range r.bitmaps {
		if k == name || strings.HasPrefix(k, prefix) {
			win32.ComRelease(&b)
			delete(r.bitmaps, k)
		}
	}
	for k := range r.images {
		if strings.HasPrefix(k, prefix) {
			delete(r.images, k)
		}
	}
}

// ensureMip 为大幅缩小的图标生成按目标物理像素预滤波的 mip（面积平均），
// 避免 D2D DrawBitmap 仅线性采样导致的小图标细节丢失/变细。
func (r *Renderer) ensureMip(name string, targetW int) string {
	key := name + "@" + strconv.Itoa(targetW)
	if _, ok := r.images[key]; ok {
		return key
	}
	src, ok := r.images[name]
	if !ok || src.w <= 0 || src.h <= 0 || targetW <= 0 || targetW >= src.w {
		return name
	}
	th := int(math.Round(float64(src.h) * float64(targetW) / float64(src.w)))
	if th < 1 {
		th = 1
	}
	dst := make([]byte, targetW*th*4)
	scaleX := float64(src.w) / float64(targetW)
	scaleY := float64(src.h) / float64(th)
	for ty := 0; ty < th; ty++ {
		sy0 := float64(ty) * scaleY
		sy1 := float64(ty+1) * scaleY
		iy0 := int(math.Floor(sy0))
		iy1 := int(math.Ceil(sy1))
		if iy1 > src.h {
			iy1 = src.h
		}
		for tx := 0; tx < targetW; tx++ {
			sx0 := float64(tx) * scaleX
			sx1 := float64(tx+1) * scaleX
			ix0 := int(math.Floor(sx0))
			ix1 := int(math.Ceil(sx1))
			if ix1 > src.w {
				ix1 = src.w
			}
			var acc [4]float64
			var wsum float64
			for sy := iy0; sy < iy1; sy++ {
				wy := math.Min(float64(sy+1), sy1) - math.Max(float64(sy), sy0)
				if wy <= 0 {
					continue
				}
				row := src.pixels[sy*src.w*4:]
				for sx := ix0; sx < ix1; sx++ {
					wx := math.Min(float64(sx+1), sx1) - math.Max(float64(sx), sx0)
					if wx <= 0 {
						continue
					}
					w := wx * wy
					wsum += w
					off := sx * 4
					acc[0] += float64(row[off]) * w
					acc[1] += float64(row[off+1]) * w
					acc[2] += float64(row[off+2]) * w
					acc[3] += float64(row[off+3]) * w
				}
			}
			off := (ty*targetW + tx) * 4
			if wsum > 0 {
				for c := 0; c < 4; c++ {
					v := acc[c]/wsum + 0.5
					if v > 255 {
						v = 255
					}
					dst[off+c] = uint8(v)
				}
			}
		}
	}
	r.images[key] = &imageData{w: targetW, h: th, pixels: dst}
	return key
}

// HasImage 返回命名图片是否存在。
func (r *Renderer) HasImage(name string) bool {
	_, ok := r.images[name]
	return ok
}

// PutImage 用直通（非预乘）RGBA 像素登记或替换命名图片。
// 若同名图片的 GPU 位图已缓存，会先释放，下一帧按新像素重建。
func (r *Renderer) PutImage(name string, w, h int, rgba []byte) {
	if w <= 0 || h <= 0 || len(rgba) < w*h*4 {
		return
	}
	px := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		a := uint32(rgba[i*4+3])
		px[i*4+0] = uint8((uint32(rgba[i*4+2])*a + 127) / 255)
		px[i*4+1] = uint8((uint32(rgba[i*4+1])*a + 127) / 255)
		px[i*4+2] = uint8((uint32(rgba[i*4+0])*a + 127) / 255)
		px[i*4+3] = uint8(a)
	}
	r.dropDerived(name)
	r.images[name] = &imageData{w: w, h: h, pixels: px}
}

// PutImagePremultipliedBGRA 直接接管调用方提供的预乘 BGRA 像素（不拷贝、不二次预乘）。
// 供波形分块缓存等复用像素缓冲的高频动态位图使用；调用方不可在替换前再修改该切片。
func (r *Renderer) PutImagePremultipliedBGRA(name string, w, h int, px []byte) {
	if w <= 0 || h <= 0 || len(px) < w*h*4 {
		return
	}
	if b, ok := r.bitmaps[name]; ok {
		win32.ComRelease(&b)
		delete(r.bitmaps, name)
	}
	r.images[name] = &imageData{w: w, h: h, pixels: px[:w*h*4]}
}

// ImageSize 返回命名图片的像素尺寸。
func (r *Renderer) ImageSize(name string) (int, int) {
	d, ok := r.images[name]
	if !ok {
		return 0, 0
	}
	return d.w, d.h
}

// ensureBitmap 为命名图片创建（或复用）D2D 位图。
func (r *Renderer) ensureBitmap(name string) uintptr {
	if b, ok := r.bitmaps[name]; ok {
		return b
	}
	if r.rt == 0 {
		return 0
	}
	d, ok := r.images[name]
	if !ok || d.w == 0 || d.h == 0 {
		return 0
	}
	size := uintptr(uint64(uint32(d.w)) | uint64(uint32(d.h))<<32)
	props := bitmapProps{Format: dxgiFormatBGRA8UNorm, AlphaMode: d2dAlphaPremultiplied, DpiX: 96, DpiY: 96}
	var bmp uintptr
	hr := win32.ComMethod(r.rt, rtCreateBitmap,
		size,
		uintptr(unsafe.Pointer(&d.pixels[0])),
		uintptr(d.w*4),
		uintptr(unsafe.Pointer(&props)),
		uintptr(unsafe.Pointer(&bmp)),
	)
	if win32.ComFailed(hr) || bmp == 0 {
		return 0
	}
	r.bitmaps[name] = bmp
	return bmp
}

// DrawImage 把命名图片拉伸绘制到 dst 矩形（CSS 逻辑像素）。
func (r *Renderer) DrawImage(name string, dst Rect) {
	r.DrawImageOpacity(name, dst, 1)
}

// DrawImageExact 跳过自动 mip 生成，直接按当前变换绘制命名图片（供自绘位图缓存使用，
// 位图本身已按目标物理像素生成，避免再次降采样造成糊化或额外开销）。
func (r *Renderer) DrawImageExact(name string, dst Rect) {
	r.drawBitmap(name, dst, 1, false)
}

// DrawImageOpacity 以给定不透明度把命名图片拉伸绘制到 dst 矩形。
func (r *Renderer) DrawImageOpacity(name string, dst Rect, opacity float32) {
	r.drawBitmap(name, dst, opacity, true)
}

// DrawImageOpacityExact 与 DrawImageExact 相同但不透明，跳过自动 mip 生成。
func (r *Renderer) DrawImageOpacityExact(name string, dst Rect, opacity float32) {
	r.drawBitmap(name, dst, opacity, false)
}

func (r *Renderer) drawBitmap(name string, dst Rect, opacity float32, allowMip bool) {
	if r.rt == 0 || dst.Empty() {
		return
	}
	use := name
	if allowMip {
		if d, ok := r.images[name]; ok && d.w > 0 && r.dpi > 0 {
			targetPx := int(math.Round(float64(dst.W() * r.dpi / 96)))
			if targetPx >= 1 && targetPx*2 <= d.w {
				use = r.ensureMip(name, targetPx)
			}
		}
	}
	bmp := r.ensureBitmap(use)
	if bmp == 0 {
		return
	}
	d := [4]float32{dst.L, dst.T, dst.R, dst.B}
	// DrawBitmap(bitmap, destRect, opacity, interpolationMode=LINEAR, srcRect=nil, transform=nil)
	win32.ComMethod(r.rt, rtDrawBitmap, bmp, uintptr(unsafe.Pointer(&d)), f32(opacity), 1, 0, 0)
}

// RemoveImage 删除命名图片并释放其 GPU 位图与派生缓存（用于动态生成的临时缓存图）。
func (r *Renderer) RemoveImage(name string) {
	if name == "" {
		return
	}
	r.dropDerived(name)
	delete(r.images, name)
}

// Prewarm 立即为指定命名图片创建 GPU 位图（用于预烘焙精灵在空闲帧同步上传，避免首次绘制时才建纹理）。
func (r *Renderer) Prewarm(name string) {
	if r == nil || r.rt == 0 || name == "" {
		return
	}
	if _, ok := r.bitmaps[name]; !ok {
		if _, ok := r.images[name]; ok {
			r.ensureBitmap(name)
		}
	}
}

// WarmStep 在给定时间预算内预创建尚未上传 GPU 的命名图片位图（D2D CreateBitmap 上传纹理）。
// 演奏中大块新贴图（如首次 JustReflec 序列）如果到首次出现才创建上传，会让 Present 等待 GPU 处理出现 100ms 级卡顿；
// 在选曲/编辑器空闲帧里提前分批上传可把这次卡顿摊平。返回 true 表示还有未预热的图片。
func (r *Renderer) WarmStep(budget time.Duration) bool {
	if r == nil || r.rt == 0 {
		return false
	}
	if !r.warmInit {
		r.warmInit = true
		r.warmList = r.warmList[:0]
		// 只预热演奏演示用到的 rf/（悠久 6 代）与 parts/（经典 5 代回落）贴图，避免把选曲/编辑器大图全部常驻 GPU。
		for name := range r.images {
			if strings.HasPrefix(name, "rf/") || strings.HasPrefix(name, "parts/") {
				r.warmList = append(r.warmList, name)
			}
		}
		r.warmIdx = 0
	}
	if r.warmIdx >= len(r.warmList) {
		return false
	}
	deadline := time.Now().Add(budget)
	for r.warmIdx < len(r.warmList) {
		name := r.warmList[r.warmIdx]
		r.warmIdx++
		if _, ok := r.bitmaps[name]; !ok {
			r.ensureBitmap(name)
		}
		if time.Now().After(deadline) {
			break
		}
	}
	return r.warmIdx < len(r.warmList)
}

// WarmDone 报告资产位图预热是否已完成。
func (r *Renderer) WarmDone() bool {
	return r == nil || r.warmIdx >= len(r.warmList)
}
