//go:build windows

package win32

import "unsafe"

// EnablePerMonitorV2DPIAwareness 在创建任何窗口之前调用，启用 Per-Monitor V2 DPI 感知。
// 资源清单里也声明了同样的设置，这里是运行时兜底（例如清单被剥离时）。
func EnablePerMonitorV2DPIAwareness() {
	const dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
	if procSetProcessDpiAwarenessContext.Find() == nil {
		r, _, _ := procSetProcessDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
		if r != 0 {
			return
		}
	}
	// 退回 Windows 8.1 的 shcore API（PROCESS_PER_MONITOR_DPI_AWARE = 2）
	if procSetProcessDpiAwareness.Find() == nil {
		r, _, _ := procSetProcessDpiAwareness.Call(2)
		if int32(uint32(r)) >= 0 {
			return
		}
	}
	if procSetProcessDPIAware.Find() == nil {
		procSetProcessDPIAware.Call()
	}
}

// SystemDPI 返回系统（主屏）DPI，失败时返回 96。
func SystemDPI() uint32 {
	if procGetDpiForSystem.Find() == nil {
		r, _, _ := procGetDpiForSystem.Call()
		if r >= 48 && r <= 1440 {
			return uint32(r)
		}
	}
	return 96
}

// WindowDPI 返回指定窗口当前所在显示器的 DPI。
func WindowDPI(hwnd uintptr) uint32 {
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		r, _, _ := procGetDpiForWindow.Call(hwnd)
		if r >= 48 && r <= 1440 {
			return uint32(r)
		}
	}
	return SystemDPI()
}

// WorkArea 返回主屏工作区（不含任务栏），单位物理像素。
func WorkArea() (x, y, w, h int) {
	var r Rect
	ok, _, _ := procSystemParametersInfoW.Call(SPI_GETWORKAREA, 0, uintptr(unsafe.Pointer(&r)), 0)
	if ok == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
		sw, _, _ := procGetSystemMetrics.Call(0)
		sh, _, _ := procGetSystemMetrics.Call(1)
		return 0, 0, int(sw), int(sh)
	}
	return int(r.Left), int(r.Top), r.Width(), r.Height()
}

// MonitorWorkArea 返回窗口所在显示器的工作区（物理像素）。
func MonitorWorkArea(hwnd uintptr) Rect {
	const monitorDefaultToNearest = 2
	hm, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if hm != 0 && procGetMonitorInfoW.Find() == nil {
		mi := monitorInfo{CbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
		r, _, _ := procGetMonitorInfoW.Call(hm, uintptr(unsafe.Pointer(&mi)))
		if r != 0 && mi.RcWork.Right > mi.RcWork.Left && mi.RcWork.Bottom > mi.RcWork.Top {
			return mi.RcWork
		}
	}
	x, y, w, h := WorkArea()
	return Rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: int32(y + h)}
}
