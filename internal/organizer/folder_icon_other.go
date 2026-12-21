//go:build !windows

package organizer

const unclassifiedIconFileName = ".folder_unclassified.ico"

// ApplyUnclassifiedFolderIcon is a no-op on non-Windows platforms.
func ApplyUnclassifiedFolderIcon(folderPath string) error {
	return nil
}

func clearFileAttrs(path string) {}
