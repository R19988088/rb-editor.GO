//go:build windows

package win32

import (
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// 原生「选择文件夹」对话框（IFileOpenDialog + FOS_PICKFOLDERS）。
// 供选曲界面的「选择歌曲目录…」使用；纯 COM 调用，不依赖浏览器内核。

var (
	ole32 = syscall.NewLazyDLL("ole32.dll")

	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")

	shell32DLL                      = syscall.NewLazyDLL("shell32.dll")
	procSHCreateItemFromParsingName = shell32DLL.NewProc("SHCreateItemFromParsingName")
)

var (
	// CLSID_FileOpenDialog {DC1C5A9C-E88A-4dde-A5A1-60F82A20AEF7}
	clsidFileOpenDialog = syscall.GUID{
		Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE,
		Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7},
	}
	// IID_IFileOpenDialog {d57c7288-d4ad-4768-be02-9d969532d960}
	iidFileOpenDialog = syscall.GUID{
		Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768,
		Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60},
	}
	// IID_IShellItem {43826d1e-e718-42ee-bc55-a1e261c37bfe}
	iidShellItem = syscall.GUID{
		Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE,
		Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE},
	}
)

const (
	fosNoChangeDir     = 0x00000008
	fosPickFolders     = 0x00000020
	fosForceFilesystem = 0x00000040
	fosPathMustExist   = 0x00000800

	// SIGDN_FILESYSPATH：取文件系统绝对路径。
	sigdnFilesysPath = 0x80058000

	// IFileOpenDialog 的 COM vtable 槽位（继承自 IModalWindow / IFileDialog）。
	vfdShow        = 3
	vfdGetOptions  = 10
	vfdSetFolder   = 12
	vfdSetOptions  = 9
	vfdSetTitle    = 17
	vfdGetResult   = 20
	vShellItemName = 5
)

func guidPtr(g *syscall.GUID) uintptr { return uintptr(unsafe.Pointer(g)) }

func hresultFailed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

// PickFolderDialog 弹出系统原生文件夹选择框。owner 为父窗口句柄；initialDir 为初始目录；
// 返回选中目录的绝对路径；用户取消返回 ("", false)。
func PickFolderDialog(owner uintptr, title, initialDir string) (string, bool) {
	// 主线程通常已是 STA（DirectWrite / 拖放 OLE）；仅在需要时初始化，S_FALSE 无需反初始化。
	hrInit, _, _ := procCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED
	if uint32(hrInit) == 0 {                        // S_OK
		defer procCoUninitialize.Call()
	}

	var dlg uintptr
	hr, _, _ := procCoCreateInstance.Call(
		guidPtr(&clsidFileOpenDialog), 0, 1, // CLSCTX_INPROC_SERVER
		guidPtr(&iidFileOpenDialog), uintptr(unsafe.Pointer(&dlg)),
	)
	if hr != 0 || dlg == 0 {
		return "", false
	}
	defer ComRelease(&dlg)

	var opts uint32
	if hr := ComMethod(dlg, vfdGetOptions, uintptr(unsafe.Pointer(&opts))); hresultFailed(hr) {
		return "", false
	}
	opts |= fosPickFolders | fosForceFilesystem | fosPathMustExist | fosNoChangeDir
	if hr := ComMethod(dlg, vfdSetOptions, uintptr(opts)); hresultFailed(hr) {
		return "", false
	}
	if title != "" {
		tb := utf16z(title)
		ComMethod(dlg, vfdSetTitle, uintptr(unsafe.Pointer(&tb[0])))
		runtime.KeepAlive(tb)
	}
	if initialDir != "" {
		var item uintptr
		pathPtr, _ := syscall.UTF16PtrFromString(initialDir)
		hr, _, _ := procSHCreateItemFromParsingName.Call(
			uintptr(unsafe.Pointer(pathPtr)), 0, guidPtr(&iidShellItem), uintptr(unsafe.Pointer(&item)),
		)
		if hr == 0 && item != 0 {
			ComMethod(dlg, vfdSetFolder, item)
			ComRelease(&item)
		}
	}

	if hr := ComMethod(dlg, vfdShow, owner); hresultFailed(hr) {
		return "", false
	}
	var item uintptr
	if hr := ComMethod(dlg, vfdGetResult, uintptr(unsafe.Pointer(&item))); hresultFailed(hr) || item == 0 {
		return "", false
	}
	defer ComRelease(&item)

	var namePtr uintptr
	if hr := ComMethod(item, vShellItemName, sigdnFilesysPath, uintptr(unsafe.Pointer(&namePtr))); hresultFailed(hr) || namePtr == 0 {
		return "", false
	}
	defer procCoTaskMemFree.Call(namePtr)

	// 读取以 NUL 结尾的 UTF-16 路径。
	var chars []uint16
	for i := 0; i < 32768; i++ {
		c := *(*uint16)(unsafe.Pointer(namePtr + uintptr(i)*2))
		if c == 0 {
			break
		}
		chars = append(chars, c)
	}
	if len(chars) == 0 {
		return "", false
	}
	return string(utf16.Decode(chars)), true
}
