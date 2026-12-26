//go:build windows

package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"rbeditor/internal/win32"
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidMMDeviceEnumerator = guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = guid{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient         = guid{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioRenderClient   = guid{0xF294ACFC, 0x3146, 0x4483, [8]byte{0xA7, 0xBF, 0xAD, 0xDC, 0xA7, 0xC2, 0x60, 0xE2}}
)

const (
	clsctxAll           = 0x17 // CLSCTX_ALL
	eRender             = 0
	eConsole            = 0
	audclntShareShared  = 0
	audclntStreamFlags0 = 0
)

// deviceFormat 是设备混音格式（GetMixFormat 的结果）。
type deviceFormat struct {
	SampleRate int
	Channels   int
	Bits       int
	IsFloat    bool
}

// wasapiHandle 持有一个在专用线程上运行的 WASAPI 渲染流。
type wasapiHandle struct {
	format  deviceFormat
	startCh chan struct{}
	stopCh  chan struct{}
	doneCh  chan struct{}
	once    sync.Once
}

func (h *wasapiHandle) start() {
	select {
	case <-h.startCh:
	default:
		close(h.startCh)
	}
}

func (h *wasapiHandle) stop() {
	h.once.Do(func() { close(h.stopCh) })
	<-h.doneCh
}

func hrFailed(r uintptr) bool { return int32(uint32(r)) < 0 }

func addrToPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// startWASAPI 在专用 OS 线程上初始化默认输出设备（共享模式）并开始渲染循环。
// 返回的 handle 在 close(startCh) 后才开始拉取 PCM；这样调用方可以先按真实设备采样率准备好混音器。
func startWASAPI(mix func([]float32, int), onErr func(error)) (*wasapiHandle, error) {
	h := &wasapiHandle{
		startCh: make(chan struct{}),
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	setup := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(h.doneCh)

		var enum, dev, client, render uintptr
		var fmtPtr uintptr
		coInited := false
		cleanup := func() {
			if render != 0 {
				win32.ComMethod(render, 2)
				render = 0
			}
			if client != 0 {
				win32.ComMethod(client, 11) // Stop
				win32.ComMethod(client, 2)
				client = 0
			}
			if dev != 0 {
				win32.ComMethod(dev, 2)
				dev = 0
			}
			if enum != 0 {
				win32.ComMethod(enum, 2)
				enum = 0
			}
			if coInited {
				procCoUninitialize.Call()
			}
		}
		fail := func(err error) {
			cleanup()
			setup <- err
		}

		hr := hrCall(procCoInitializeEx.Addr(), 0, 0) // COINIT_MULTITHREADED
		if hrFailed(hr) {
			fail(fmt.Errorf("wasapi: CoInitializeEx 失败 0x%08x", uint32(hr)))
			return
		}
		coInited = true

		hr = hrCall(procCoCreateInstance.Addr(),
			uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, clsctxAll,
			uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(&enum)))
		if hrFailed(hr) {
			fail(fmt.Errorf("wasapi: 创建 IMMDeviceEnumerator 失败 0x%08x", uint32(hr)))
			return
		}
		hr = win32.ComMethod(enum, 4, eRender, eConsole, uintptr(unsafe.Pointer(&dev)))
		if hrFailed(hr) {
			fail(fmt.Errorf("wasapi: 获取默认输出设备失败 0x%08x", uint32(hr)))
			return
		}
		hr = win32.ComMethod(dev, 3,
			uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&client)))
		if hrFailed(hr) {
			fail(fmt.Errorf("wasapi: 激活 IAudioClient 失败 0x%08x", uint32(hr)))
			return
		}
		hr = win32.ComMethod(client, 8, uintptr(unsafe.Pointer(&fmtPtr)))
		if hrFailed(hr) || fmtPtr == 0 {
			fail(fmt.Errorf("wasapi: GetMixFormat 失败 0x%08x", uint32(hr)))
			return
		}
		format, err := parseMixFormat(fmtPtr)
		if err != nil {
			procCoTaskMemFree.Call(fmtPtr)
			fail(err)
			return
		}
		// 共享模式默认缓冲通常只有 10ms 左右；先尝试 50ms，失败则退回设备默认值
		hr = win32.ComMethod(client, 3, audclntShareShared, audclntStreamFlags0,
			uintptr(50*10000), 0, fmtPtr, 0)
		if hrFailed(hr) {
			hr = win32.ComMethod(client, 3, audclntShareShared, audclntStreamFlags0, 0, 0, fmtPtr, 0)
		}
		procCoTaskMemFree.Call(fmtPtr)
		if hrFailed(hr) {
			fail(fmt.Errorf("wasapi: Initialize 失败 0x%08x", uint32(hr)))
			return
		}
		var bufFrames uint32
		hr = win32.ComMethod(client, 4, uintptr(unsafe.Pointer(&bufFrames)))
		if hrFailed(hr) || bufFrames == 0 {
			fail(fmt.Errorf("wasapi: GetBufferSize 失败 0x%08x", uint32(hr)))
			return
		}
		hr = win32.ComMethod(client, 14,
			uintptr(unsafe.Pointer(&iidIAudioRenderClient)), uintptr(unsafe.Pointer(&render)))
		if hrFailed(hr) {
			fail(fmt.Errorf("wasapi: GetService(IAudioRenderClient) 失败 0x%08x", uint32(hr)))
			return
		}
		h.format = format
		setup <- nil

		// 等调用方按真实设备格式准备好混音器后再开始
		select {
		case <-h.startCh:
		case <-h.stopCh:
			cleanup()
			return
		}
		hr = win32.ComMethod(client, 10) // Start
		if hrFailed(hr) {
			onErr(fmt.Errorf("wasapi: Start 失败 0x%08x", uint32(hr)))
			cleanup()
			return
		}
		runRenderLoop(client, render, bufFrames, format, mix, onErr, h.stopCh)
		cleanup()
	}()

	if err := <-setup; err != nil {
		<-h.doneCh
		return nil, err
	}
	return h, nil
}

func hrCall(fn uintptr, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(fn, args...)
	return r
}

func parseMixFormat(fmtPtr uintptr) (deviceFormat, error) {
	head := unsafe.Slice((*byte)(addrToPtr(fmtPtr)), 18)
	tag := binary.LittleEndian.Uint16(head[0:2])
	channels := int(binary.LittleEndian.Uint16(head[2:4]))
	sampleRate := int(binary.LittleEndian.Uint32(head[4:8]))
	bits := int(binary.LittleEndian.Uint16(head[14:16]))
	cbSize := int(binary.LittleEndian.Uint16(head[16:18]))
	isFloat := tag == 3
	if tag == 0xFFFE {
		if cbSize < 22 {
			return deviceFormat{}, errors.New("wasapi: WAVEFORMATEXTENSIBLE 长度不足")
		}
		ext := unsafe.Slice((*byte)(addrToPtr(fmtPtr)), 18+22)
		sub := binary.LittleEndian.Uint32(ext[24:28])
		switch sub {
		case 1:
			isFloat = false
		case 3:
			isFloat = true
		default:
			return deviceFormat{}, fmt.Errorf("wasapi: 不支持的设备混音子格式 %d", sub)
		}
	} else if tag != 1 && tag != 3 {
		return deviceFormat{}, fmt.Errorf("wasapi: 不支持的设备混音格式 tag=%d", tag)
	}
	if channels <= 0 || sampleRate <= 0 {
		return deviceFormat{}, errors.New("wasapi: 设备混音格式参数无效")
	}
	if isFloat && bits != 32 {
		return deviceFormat{}, fmt.Errorf("wasapi: 不支持 %d 位浮点设备格式", bits)
	}
	if !isFloat && bits != 16 && bits != 32 {
		return deviceFormat{}, fmt.Errorf("wasapi: 不支持 %d 位整数设备格式", bits)
	}
	return deviceFormat{SampleRate: sampleRate, Channels: channels, Bits: bits, IsFloat: isFloat}, nil
}

func runRenderLoop(client, render uintptr, bufFrames uint32, format deviceFormat,
	mix func([]float32, int), onErr func(error), stopCh <-chan struct{}) {
	stereo := make([]float32, int(bufFrames)*2)
	for {
		select {
		case <-stopCh:
			return
		default:
		}
		var pad uint32
		hr := win32.ComMethod(client, 6, uintptr(unsafe.Pointer(&pad)))
		if hrFailed(hr) {
			onErr(fmt.Errorf("wasapi: GetCurrentPadding 失败 0x%08x", uint32(hr)))
			return
		}
		if pad >= bufFrames {
			time.Sleep(2 * time.Millisecond)
			continue
		}
		avail := int(bufFrames - pad)
		mix(stereo, avail)
		if err := submitFrames(render, stereo, avail, format); err != nil {
			onErr(err)
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func submitFrames(render uintptr, stereo []float32, frames int, format deviceFormat) error {
	var dataPtr uintptr
	hr := win32.ComMethod(render, 3, uintptr(frames), uintptr(unsafe.Pointer(&dataPtr)))
	if hrFailed(hr) || dataPtr == 0 {
		return fmt.Errorf("wasapi: IAudioRenderClient.GetBuffer 失败 0x%08x", uint32(hr))
	}
	ch := format.Channels
	if ch <= 0 {
		ch = 2
	}
	switch {
	case format.IsFloat && format.Bits == 32:
		dst := unsafe.Slice((*float32)(addrToPtr(dataPtr)), frames*ch)
		for i := 0; i < frames; i++ {
			l, r := stereo[i*2], stereo[i*2+1]
			if ch == 1 {
				dst[i] = (l + r) * 0.5
			} else {
				dst[i*ch] = l
				dst[i*ch+1] = r
				for c := 2; c < ch; c++ {
					dst[i*ch+c] = 0
				}
			}
		}
	case !format.IsFloat && format.Bits == 16:
		dst := unsafe.Slice((*int16)(addrToPtr(dataPtr)), frames*ch)
		for i := 0; i < frames; i++ {
			l, r := stereo[i*2], stereo[i*2+1]
			if ch == 1 {
				dst[i] = floatToS16((l + r) * 0.5)
			} else {
				dst[i*ch] = floatToS16(l)
				dst[i*ch+1] = floatToS16(r)
				for c := 2; c < ch; c++ {
					dst[i*ch+c] = 0
				}
			}
		}
	case !format.IsFloat && format.Bits == 32:
		dst := unsafe.Slice((*int32)(addrToPtr(dataPtr)), frames*ch)
		for i := 0; i < frames; i++ {
			l, r := stereo[i*2], stereo[i*2+1]
			if ch == 1 {
				dst[i] = floatToS32((l + r) * 0.5)
			} else {
				dst[i*ch] = floatToS32(l)
				dst[i*ch+1] = floatToS32(r)
				for c := 2; c < ch; c++ {
					dst[i*ch+c] = 0
				}
			}
		}
	default:
		win32.ComMethod(render, 4, uintptr(frames), 0)
		return fmt.Errorf("wasapi: 不支持的输出格式 bits=%d float=%v", format.Bits, format.IsFloat)
	}
	hr = win32.ComMethod(render, 4, uintptr(frames), 0)
	if hrFailed(hr) {
		return fmt.Errorf("wasapi: IAudioRenderClient.ReleaseBuffer 失败 0x%08x", uint32(hr))
	}
	return nil
}

func floatToS16(v float32) int16 {
	f := float64(v)
	if math.IsNaN(f) {
		return 0
	}
	if f >= 1 {
		return 32767
	}
	if f <= -1 {
		return -32768
	}
	return int16(math.Round(f * 32767))
}

func floatToS32(v float32) int32 {
	f := float64(v)
	if math.IsNaN(f) {
		return 0
	}
	if f >= 1 {
		return 2147483647
	}
	if f <= -1 {
		return -2147483648
	}
	return int32(math.Round(f * 2147483647))
}
