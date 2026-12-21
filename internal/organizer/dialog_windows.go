//go:build windows

package organizer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	createNoWindow        = 0x08000000
	coinitApartmentThread = 0x00000002
	coinitDisableOLE1DDE  = 0x00000004
	clsctxInprocServer    = 0x00000001
	fosNoChangeDir        = 0x00000008
	fosPickFolders        = 0x00000020
	fosForceFileSystem    = 0x00000040
	sigdnFileSysPath      = 0x80058000
	hresultCancelled      = 0x800704C7
	bifReturnOnlyFSDirs   = 0x00000001
	bifEditBox            = 0x00000010
	bifNewDialogStyle     = 0x00000040
	winMaxPath            = 260
	spiGetWorkArea        = 0x0030
	smCxScreen            = 0
	smCyScreen            = 1
	smXvScreen            = 76
	smYvScreen            = 77
	smCxVScreen           = 78
	smCyVScreen           = 79
)

var (
	modOle32    = syscall.NewLazyDLL("ole32.dll")
	modShell32  = syscall.NewLazyDLL("shell32.dll")
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procCoInitializeEx        = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize        = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance      = modOle32.NewProc("CoCreateInstance")
	procCoTaskMemFree         = modOle32.NewProc("CoTaskMemFree")
	procSHBrowseForFolderW    = modShell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW  = modShell32.NewProc("SHGetPathFromIDListW")
	procGetForegroundWindow   = modUser32.NewProc("GetForegroundWindow")
	procSystemParametersInfoW = modUser32.NewProc("SystemParametersInfoW")
	procGetSystemMetrics      = modUser32.NewProc("GetSystemMetrics")
	procLstrlenW              = modKernel32.NewProc("lstrlenW")
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidFileOpenDialog = comGUID{
		Data1: 0xDC1C5A9C,
		Data2: 0xE88A,
		Data3: 0x4DDE,
		Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7},
	}
	iidIFileOpenDialog = comGUID{
		Data1: 0xD57C7288,
		Data2: 0xD4AD,
		Data3: 0x4768,
		Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60},
	}
)

type iFileOpenDialogVtbl struct {
	QueryInterface      uintptr
	AddRef              uintptr
	Release             uintptr
	Show                uintptr
	SetFileTypes        uintptr
	SetFileTypeIndex    uintptr
	GetFileTypeIndex    uintptr
	Advise              uintptr
	Unadvise            uintptr
	SetOptions          uintptr
	GetOptions          uintptr
	SetDefaultFolder    uintptr
	SetFolder           uintptr
	GetFolder           uintptr
	GetCurrentSelection uintptr
	SetFileName         uintptr
	GetFileName         uintptr
	SetTitle            uintptr
	SetOkButtonLabel    uintptr
	SetFileNameLabel    uintptr
	GetResult           uintptr
}

type iFileOpenDialog struct {
	vtbl *iFileOpenDialogVtbl
}

type iShellItemVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	BindToHandler  uintptr
	GetParent      uintptr
	GetDisplayName uintptr
}

type iShellItem struct {
	vtbl *iShellItemVtbl
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

func browseFolderModern(title string) (string, bool, error) {
	var dialog *iFileOpenDialog
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)),
		uintptr(unsafe.Pointer(&dialog)),
	)
	if hr != 0 || dialog == nil {
		return "", false, fmt.Errorf("CoCreateInstance(FileOpenDialog) failed: 0x%x", uint32(hr))
	}
	defer syscall.SyscallN(dialog.vtbl.Release, uintptr(unsafe.Pointer(dialog)))

	var opts uint32
	hr, _, _ = syscall.SyscallN(dialog.vtbl.GetOptions, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&opts)))
	if hr != 0 {
		return "", false, fmt.Errorf("GetOptions failed: 0x%x", uint32(hr))
	}

	opts |= fosPickFolders | fosForceFileSystem | fosNoChangeDir
	hr, _, _ = syscall.SyscallN(dialog.vtbl.SetOptions, uintptr(unsafe.Pointer(dialog)), uintptr(opts))
	if hr != 0 {
		return "", false, fmt.Errorf("SetOptions failed: 0x%x", uint32(hr))
	}

	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", true, fmt.Errorf("제목 인코딩 오류: %w", err)
	}
	_, _, _ = syscall.SyscallN(dialog.vtbl.SetTitle, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(titlePtr)))

	owner, _, _ := procGetForegroundWindow.Call()
	hr, _, _ = syscall.SyscallN(dialog.vtbl.Show, uintptr(unsafe.Pointer(dialog)), owner)
	if uint32(hr) == hresultCancelled {
		return "", true, nil
	}
	if hr != 0 {
		return "", true, fmt.Errorf("폴더 선택 대화상자 오류: 0x%x", uint32(hr))
	}

	var item *iShellItem
	hr, _, _ = syscall.SyscallN(dialog.vtbl.GetResult, uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&item)))
	if hr != 0 || item == nil {
		return "", true, fmt.Errorf("선택한 폴더 결과를 가져올 수 없습니다: 0x%x", uint32(hr))
	}
	defer syscall.SyscallN(item.vtbl.Release, uintptr(unsafe.Pointer(item)))

	var pszPath *uint16
	hr, _, _ = syscall.SyscallN(
		item.vtbl.GetDisplayName,
		uintptr(unsafe.Pointer(item)),
		sigdnFileSysPath,
		uintptr(unsafe.Pointer(&pszPath)),
	)
	if hr != 0 || pszPath == nil {
		return "", true, fmt.Errorf("선택한 폴더의 경로를 가져올 수 없습니다: 0x%x", uint32(hr))
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(pszPath)))

	n, _, _ := procLstrlenW.Call(uintptr(unsafe.Pointer(pszPath)))
	if n == 0 {
		return "", true, nil
	}
	return syscall.UTF16ToString(unsafe.Slice(pszPath, int(n))), true, nil
}

func browseFolderLegacy(title string) (string, error) {
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", fmt.Errorf("제목 인코딩 오류: %w", err)
	}

	var displayBuf [winMaxPath]uint16
	owner, _, _ := procGetForegroundWindow.Call()

	bi := browseInfoW{
		hwndOwner:      owner,
		pszDisplayName: &displayBuf[0],
		lpszTitle:      titlePtr,
		ulFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle | bifEditBox,
	}

	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", nil
	}
	defer procCoTaskMemFree.Call(pidl)

	var pathBuf [winMaxPath]uint16
	ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
	if ok == 0 {
		return "", fmt.Errorf("선택한 폴더의 경로를 가져올 수 없습니다.")
	}

	return syscall.UTF16ToString(pathBuf[:]), nil
}

// BrowseFolder opens a modern Windows Explorer-style folder selection dialog (IFileOpenDialog).
func BrowseFolder(title string) (string, error) {
	// Run on a dedicated locked OS thread so COM STA initialization is completely safe.
	type result struct {
		path string
		err  error
	}
	ch := make(chan result, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThread|coinitDisableOLE1DDE)
		if hr == 0 || hr == 1 {
			defer procCoUninitialize.Call()
		}

		path, handled, err := browseFolderModern(title)
		if handled {
			ch <- result{path: path, err: err}
			return
		}

		legacyPath, legacyErr := browseFolderLegacy(title)
		ch <- result{path: legacyPath, err: legacyErr}
	}()

	res := <-ch
	return res.path, res.err
}

// OpenFolder opens the specified directory in Windows File Explorer.
func OpenFolder(path string) error {
	cmd := exec.Command("explorer.exe", filepath.Clean(path))
	return cmd.Start()
}

// OpenFile opens a file (such as the bundled PDF manual) with the Windows default application.
func OpenFile(path string) error {
	clean := filepath.Clean(path)
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", clean)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.Start()
}

func resolveLaunchBounds(wb *WindowBounds) WindowBounds {
	var wa winRect
	ok, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if ok == 0 || wa.Right <= wa.Left || wa.Bottom <= wa.Top {
		sw, _, _ := procGetSystemMetrics.Call(smCxScreen)
		sh, _, _ := procGetSystemMetrics.Call(smCyScreen)
		wa = winRect{Left: 0, Top: 0, Right: int32(sw), Bottom: int32(sh)}
		if wa.Right <= 0 {
			wa.Right = 1920
		}
		if wa.Bottom <= 0 {
			wa.Bottom = 1080
		}
	}

	workW := int(wa.Right - wa.Left)
	workH := int(wa.Bottom - wa.Top)

	defaultW := 1320
	defaultH := 880
	if defaultW > workW-40 && workW > 600 {
		defaultW = workW - 40
	}
	if defaultH > workH-40 && workH > 500 {
		defaultH = workH - 40
	}

	centered := WindowBounds{
		X:      int(wa.Left) + (workW-defaultW)/2,
		Y:      int(wa.Top) + (workH-defaultH)/2,
		Width:  defaultW,
		Height: defaultH,
		Saved:  true,
	}

	if wb == nil || !wb.Saved || wb.Width < 500 || wb.Height < 360 {
		return centered
	}

	// Verify saved coordinates are still visible within the virtual desktop (handles multi-monitor unplugs).
	vx, _, _ := procGetSystemMetrics.Call(smXvScreen)
	vy, _, _ := procGetSystemMetrics.Call(smYvScreen)
	vw, _, _ := procGetSystemMetrics.Call(smCxVScreen)
	vh, _, _ := procGetSystemMetrics.Call(smCyVScreen)
	vLeft := int(int32(vx))
	vTop := int(int32(vy))
	vRight := vLeft + int(vw)
	vBottom := vTop + int(vh)
	if vw == 0 || vh == 0 {
		vLeft, vTop = int(wa.Left), int(wa.Top)
		vRight, vBottom = int(wa.Right), int(wa.Bottom)
	}

	// Require at least 120px of the title bar / window to be visible inside the virtual screen.
	if wb.X+120 < vLeft || wb.X > vRight-120 || wb.Y+20 < vTop || wb.Y > vBottom-80 {
		return centered
	}

	return *wb
}

// OpenAppWindow launches the embedded web UI in Edge/Chrome app mode on Windows 11.
func OpenAppWindow(url string, wb *WindowBounds) error {
	b := resolveLaunchBounds(wb)
	sizeArg := fmt.Sprintf("--window-size=%d,%d", b.Width, b.Height)
	posArg := fmt.Sprintf("--window-position=%d,%d", b.X, b.Y)

	edgePaths := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
	}
	for _, p := range edgePaths {
		if _, err := os.Stat(p); err == nil {
			cmd := exec.Command(p, "--app="+url, sizeArg, posArg)
			return cmd.Start()
		}
	}

	chromePaths := []string{
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, p := range chromePaths {
		if _, err := os.Stat(p); err == nil {
			cmd := exec.Command(p, "--app="+url, sizeArg, posArg)
			return cmd.Start()
		}
	}

	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.Start()
}
