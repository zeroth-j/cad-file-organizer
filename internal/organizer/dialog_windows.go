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
)

var (
	modOle32   = syscall.NewLazyDLL("ole32.dll")
	modShell32 = syscall.NewLazyDLL("shell32.dll")
	modUser32  = syscall.NewLazyDLL("user32.dll")

	procCoInitializeEx       = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize       = modOle32.NewProc("CoUninitialize")
	procCoTaskMemFree        = modOle32.NewProc("CoTaskMemFree")
	procSHBrowseForFolderW   = modShell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = modShell32.NewProc("SHGetPathFromIDListW")
	procGetForegroundWindow  = modUser32.NewProc("GetForegroundWindow")
)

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

// OpenAppWindow launches the embedded web UI in Edge/Chrome app mode on Windows 11.
func OpenAppWindow(url string) error {
	edgePaths := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
	}
	for _, p := range edgePaths {
		if _, err := os.Stat(p); err == nil {
			cmd := exec.Command(p, "--app="+url, "--window-size=1320,880")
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
			cmd := exec.Command(p, "--app="+url, "--window-size=1320,880")
			return cmd.Start()
		}
	}

	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.Start()
}
