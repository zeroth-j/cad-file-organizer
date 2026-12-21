//go:build !windows

package organizer

import (
	"fmt"
	"os/exec"
)

// BrowseFolder returns an informative error on non-Windows hosts; users can type paths manually.
func BrowseFolder(title string) (string, error) {
	return "", fmt.Errorf("폴더 선택 창은 Windows 환경에서 지원됩니다. 경로를 직접 입력해 주세요.")
}

// OpenFolder attempts xdg-open on Linux.
func OpenFolder(path string) error {
	return exec.Command("xdg-open", path).Start()
}

// OpenFile attempts xdg-open on Linux.
func OpenFile(path string) error {
	return exec.Command("xdg-open", path).Start()
}

// OpenAppWindow attempts xdg-open on Linux.
func OpenAppWindow(url string, _ *WindowBounds) error {
	return exec.Command("xdg-open", url).Start()
}
