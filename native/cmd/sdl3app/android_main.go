//go:build android

package main

/*
#include <stdlib.h>
*/
import "C"

import "runtime"

// SDL_main 由 SDLActivity 的 SDLThread 通过 nativeRunMain 调用。
// 必须锁定在调用线程执行整个 SDL 生命周期（SDL 要求视频/事件在同一线程）。
//
//export SDL_main
func SDL_main(argc C.int, argv **C.char) C.int {
	runtime.LockOSThread()
	return C.int(run([]string{"-screen", "select", "-frames", "0"}))
}
