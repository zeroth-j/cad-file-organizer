//go:build windows

package organizer

import (
	_ "embed"
	"os"
	"path/filepath"
	"syscall"
)

//go:embed assets/unclassified_folder.ico
var unclassifiedFolderICO []byte

const unclassifiedIconFileName = ".folder_unclassified.ico"

// ApplyUnclassifiedFolderIcon writes a custom orange '?' folder icon and desktop.ini
// so Windows Explorer and Total Commander clearly distinguish the unclassified folder.
func ApplyUnclassifiedFolderIcon(folderPath string) error {
	if folderPath == "" {
		return nil
	}
	if err := os.MkdirAll(folderPath, 0o755); err != nil {
		return err
	}

	icoPath := filepath.Join(folderPath, unclassifiedIconFileName)
	iniPath := filepath.Join(folderPath, "desktop.ini")

	// Clear hidden/system/readonly before overwriting existing files.
	clearFileAttrs(icoPath)
	clearFileAttrs(iniPath)

	if err := os.WriteFile(icoPath, unclassifiedFolderICO, 0o644); err != nil {
		return err
	}
	iniContent := "[.ShellClassInfo]\r\nIconResource=" + unclassifiedIconFileName + ",0\r\n"
	if err := os.WriteFile(iniPath, []byte(iniContent), 0o644); err != nil {
		return err
	}

	// Mark icon & desktop.ini as Hidden + System.
	setFileAttrs(icoPath, syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM)
	setFileAttrs(iniPath, syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM)

	// Windows Shell requires the directory itself to have ReadOnly set to read desktop.ini.
	// On directories this does NOT block creating/deleting/modifying files inside.
	if p, err := syscall.UTF16PtrFromString(folderPath); err == nil {
		if attrs, err := syscall.GetFileAttributes(p); err == nil {
			_ = syscall.SetFileAttributes(p, attrs|syscall.FILE_ATTRIBUTE_READONLY)
		}
	}
	return nil
}

func clearFileAttrs(path string) {
	if p, err := syscall.UTF16PtrFromString(path); err == nil {
		_ = syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_NORMAL)
	}
}

func setFileAttrs(path string, attrs uint32) {
	if p, err := syscall.UTF16PtrFromString(path); err == nil {
		_ = syscall.SetFileAttributes(p, attrs)
	}
}
