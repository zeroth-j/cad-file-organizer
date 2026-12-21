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
	modOle32   = syscall.NewLazyDLL("ole32.dll")
	modShell32 = syscall.NewLazyDLL("shell32.dll")
	modUser32  = syscall.NewLazyDLL("user32.dll")

	procCoInitializeEx        = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize        = modOle32.NewProc("CoUninitialize")
	procCoTaskMemFree         = modOle32.NewProc("CoTaskMemFree")
	procSHBrowseForFolderW    = modShell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW  = modShell32.NewProc("SHGetPathFromIDListW")
	procGetForegroundWindow   = modUser32.NewProc("GetForegroundWindow")
	procSystemParametersInfoW = modUser32.NewProc("SystemParametersInfoW")
	procGetSystemMetrics      = modUser32.NewProc("GetSystemMetrics")
)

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

// BrowseFolder opens a native Win32 folder selection dialog directly without PowerShell.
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

		hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThread)
		if hr == 0 || hr == 1 {
			defer procCoUninitialize.Call()
		}

		titlePtr, err := syscall.UTF16PtrFromString(title)
		if err != nil {
			ch <- result{err: fmt.Errorf("제목 인코딩 오류: %w", err)}
			return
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
			// User clicked Cancel or closed the dialog.
			ch <- result{path: "", err: nil}
			return
		}
		defer procCoTaskMemFree.Call(pidl)

		var pathBuf [winMaxPath]uint16
		ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
		if ok == 0 {
			ch <- result{err: fmt.Errorf("선택한 폴더의 경로를 가져올 수 없습니다.")}
			return
		}

		ch <- result{path: syscall.UTF16ToString(pathBuf[:]), err: nil}
	}()

	res := <-ch
	return res.path, res.err
}

// OpenFolder opens the specified directory in Windows File Explorer.
func OpenFolder(path string) error {
	cmd := exec.Command("explorer.exe", filepath.Clean(path))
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
