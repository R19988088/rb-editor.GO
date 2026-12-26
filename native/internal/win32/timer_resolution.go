package win32

import "syscall"

var (
	winmmDLL      = syscall.NewLazyDLL("winmm.dll")
	procTimeBegin = winmmDLL.NewProc("timeBeginPeriod")
	procTimeEnd   = winmmDLL.NewProc("timeEndPeriod")
)

// TimeBeginPeriod 请求 1ms 系统定时器分辨率：默认 15.625ms 粒度下 16ms 的 SetTimer
// 会实际退化成 15/31ms 交替触发，演奏帧率在 30~60fps 之间抖动；提升分辨率后 16ms 定时器才稳定。
func TimeBeginPeriod(ms uint32) {
	if err := procTimeBegin.Find(); err == nil {
		_, _, _ = procTimeBegin.Call(uintptr(ms))
	}
}

// TimeEndPeriod 与 TimeBeginPeriod 成对调用，退出前恢复系统定时器分辨率。
func TimeEndPeriod(ms uint32) {
	if err := procTimeEnd.Find(); err == nil {
		_, _, _ = procTimeEnd.Call(uintptr(ms))
	}
}
