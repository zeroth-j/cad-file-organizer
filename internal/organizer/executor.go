package organizer

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Execute applies the user-selected plan items and records an undo manifest.
func Execute(req ExecuteRequest) (*RunManifest, error) {
	runID := time.Now().Format("20060102_150405")
	quarantineDir := strings.TrimSpace(req.QuarantineDir)
	if quarantineDir == "" {
		base := req.TargetDir
		if base == "" {
			base = req.SourceDir
		}
		quarantineDir = filepath.Join(base, "_정리보관함")
	}

	manifest := &RunManifest{
		RunID:         runID,
		Timestamp:     time.Now(),
		SourceDir:     req.SourceDir,
		TargetDir:     req.TargetDir,
		QuarantineDir: quarantineDir,
		Mode:          req.Mode,
		Entries:       make([]ManifestEntry, 0, len(req.Items)),
	}

	if req.Mode != "copy" {
		req.Mode = "move"
	}

	runQuarantineDir := filepath.Join(quarantineDir, runID)
	unknownVendor := sanitizeFolderName(req.UnknownVendor)
	if unknownVendor == "" {
		unknownVendor = "미분류_업체"
	}
	unclassifiedDirs := make(map[string]bool)

	for _, item := range req.Items {
		if !item.Selected || item.Type == ItemSkip {
			continue
		}

		entry := ManifestEntry{
			SourcePath: item.SourcePath,
			Size:       item.Size,
			ItemType:   string(item.Type),
			Reason:     item.Reason,
		}

		switch item.Type {
		case ItemMove:
			target := item.TargetPath
			if target == "" {
				entry.Error = "대상 경로가 비어 있습니다."
				manifest.FailCount++
				manifest.Entries = append(manifest.Entries, entry)
				continue
			}
			// Re-verify conflict if overwrite is disabled
			if req.Conflict != "overwrite" {
				if _, err := os.Stat(target); err == nil && !strings.EqualFold(filepath.Clean(target), filepath.Clean(item.SourcePath)) {
					if req.Conflict == "skip" {
						entry.Error = "대상 파일이 이미 존재하여 건너뛰었습니다."
						manifest.Entries = append(manifest.Entries, entry)
						continue
					}
					target = uniqueFilePath(target)
				}
			}
			var opErr error
			if req.Mode == "copy" {
				entry.Action = "copy"
				opErr = copyFile(item.SourcePath, target)
			} else {
				entry.Action = "move"
				opErr = moveFile(item.SourcePath, target)
			}
			entry.TargetPath = target
			if opErr != nil {
				entry.Error = opErr.Error()
				manifest.FailCount++
			} else {
				entry.Success = true
				manifest.SuccessCount++
				manifest.MovedCount++
				if item.Vendor == unknownVendor {
					if vDir := findVendorFolderPath(target, req.TargetDir, unknownVendor); vDir != "" {
						unclassifiedDirs[vDir] = true
					}
				}
			}

		case ItemDuplicate:
			if req.DupeAction == "delete" {
				entry.Action = "delete"
				if err := os.Remove(item.SourcePath); err != nil {
					entry.Error = err.Error()
					manifest.FailCount++
				} else {
					entry.Success = true
					manifest.SuccessCount++
					manifest.DupeCount++
					manifest.DeletedCount++
					manifest.ReclaimBytes += item.Size
				}
			} else {
				entry.Action = "quarantine"
				dst := filepath.Join(runQuarantineDir, "중복파일", item.RelSourcePath)
				dst = uniqueFilePath(dst)
				entry.TargetPath = dst
				if err := moveFile(item.SourcePath, dst); err != nil {
					entry.Error = err.Error()
					manifest.FailCount++
				} else {
					entry.Success = true
					manifest.SuccessCount++
					manifest.DupeCount++
					manifest.ReclaimBytes += item.Size
				}
			}

		case ItemDummy:
			if req.DummyAction == "delete" {
				entry.Action = "delete"
				if err := os.Remove(item.SourcePath); err != nil {
					entry.Error = err.Error()
					manifest.FailCount++
				} else {
					entry.Success = true
					manifest.SuccessCount++
					manifest.DummyCount++
					manifest.DeletedCount++
					manifest.ReclaimBytes += item.Size
				}
			} else {
				entry.Action = "quarantine"
				dst := filepath.Join(runQuarantineDir, "더미파일", item.RelSourcePath)
				dst = uniqueFilePath(dst)
				entry.TargetPath = dst
				if err := moveFile(item.SourcePath, dst); err != nil {
					entry.Error = err.Error()
					manifest.FailCount++
				} else {
					entry.Success = true
					manifest.SuccessCount++
					manifest.DummyCount++
					manifest.ReclaimBytes += item.Size
				}
			}
		}

		manifest.Entries = append(manifest.Entries, entry)
	}

	if req.CleanEmptyDir {
		if req.Mode == "move" && req.SourceDir != "" {
			manifest.RemovedDirs += removeEmptyDirs(req.SourceDir, quarantineDir)
		}
		if req.TargetDir != "" && !strings.EqualFold(filepath.Clean(req.TargetDir), filepath.Clean(req.SourceDir)) {
			manifest.RemovedDirs += removeEmptyDirs(req.TargetDir, quarantineDir)
		}
	}

	// Mark unclassified vendor folders with a distinct orange '?' folder icon.
	for vDir := range unclassifiedDirs {
		if _, err := os.Stat(vDir); err == nil {
			_ = ApplyUnclassifiedFolderIcon(vDir)
		}
	}

	if err := saveManifest(manifest); err != nil {
		return manifest, fmt.Errorf("작업은 완료되었으나 복원 로그 저장 실패: %w", err)
	}
	return manifest, nil
}

// ListHistory returns saved run manifests newest first.
func ListHistory() ([]RunManifest, error) {
	dir := HistoryDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []RunManifest{}, nil
		}
		return nil, err
	}
	var list []RunManifest
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		data, rErr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rErr != nil {
			continue
		}
		var m RunManifest
		if json.Unmarshal(data, &m) == nil {
			list = append(list, m)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].Timestamp.After(list[j].Timestamp)
	})
	return list, nil
}

// UndoRun restores moved/quarantined files from a manifest back to their original locations.
func UndoRun(runID string) (*UndoResult, error) {
	manifestPath := filepath.Join(HistoryDir(), runID+".json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("실행 기록을 찾을 수 없습니다: %s", runID)
	}
	var m RunManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("실행 기록 파일 손상: %w", err)
	}
	res := &UndoResult{RunID: runID}

	for i := len(m.Entries) - 1; i >= 0; i-- {
		e := m.Entries[i]
		if !e.Success {
			continue
		}
		switch e.Action {
		case "move", "quarantine":
			if e.TargetPath == "" {
				res.SkippedCount++
				continue
			}
			if _, statErr := os.Stat(e.TargetPath); os.IsNotExist(statErr) {
				res.SkippedCount++
				continue
			}
			restoreDst := e.SourcePath
			if _, statErr := os.Stat(restoreDst); statErr == nil {
				restoreDst = uniqueFilePath(restoreDst)
			}
			if err := moveFile(e.TargetPath, restoreDst); err != nil {
				res.FailCount++
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", e.TargetPath, err))
			} else {
				res.RestoredCount++
			}
		case "copy":
			if e.TargetPath == "" {
				res.SkippedCount++
				continue
			}
			if err := os.Remove(e.TargetPath); err != nil {
				if os.IsNotExist(err) {
					res.SkippedCount++
				} else {
					res.FailCount++
					res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", e.TargetPath, err))
				}
			} else {
				res.RemovedCopies++
			}
		case "delete":
			// Permanent deletes cannot be restored.
			res.SkippedCount++
		}
	}

	// Clean up empty folders created by the run in targetDir and quarantineDir
	if m.TargetDir != "" {
		_ = removeEmptyDirs(m.TargetDir, "")
	}
	if m.QuarantineDir != "" {
		runQ := filepath.Join(m.QuarantineDir, runID)
		_ = removeEmptyDirs(runQ, "")
		_ = os.Remove(runQ)
		_ = os.Remove(m.QuarantineDir)
	}

	m.Undone = true
	_ = saveManifest(&m)
	return res, nil
}

func saveManifest(m *RunManifest) error {
	dir := HistoryDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, m.RunID+".json"), data, 0o644)
}

func findVendorFolderPath(targetFilePath, targetRoot, vendorName string) string {
	if vendorName == "" {
		return ""
	}
	dir := filepath.Dir(targetFilePath)
	rootClean := filepath.Clean(targetRoot)
	for {
		if strings.EqualFold(filepath.Base(dir), vendorName) {
			return dir
		}
		if strings.EqualFold(filepath.Clean(dir), rootClean) {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func moveFile(src, dst string) error {
	dstDir := filepath.Dir(dst)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Cross-drive move fallback: copy then remove source
	if err := copyFile(src, dst); err != nil {
		pruneEmptyParents(dstDir, 4)
		return err
	}
	return os.Remove(src)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	fi, err := in.Stat()
	if err != nil {
		return err
	}

	dstDir := filepath.Dir(dst)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}

	out, err := os.Create(dst)
	if err != nil {
		pruneEmptyParents(dstDir, 4)
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		pruneEmptyParents(dstDir, 4)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		pruneEmptyParents(dstDir, 4)
		return err
	}
	_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime())
	return nil
}

func pruneEmptyParents(dir string, maxDepth int) {
	cur := dir
	for i := 0; i < maxDepth; i++ {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) != 0 {
			return
		}
		if os.Remove(cur) != nil {
			return
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return
		}
		cur = parent
	}
}

func uniqueFilePath(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	dir := filepath.Dir(p)
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(filepath.Base(p), ext)
	for i := 1; i < 10000; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return p
}

func removeEmptyDirs(root, protectDir string) int {
	var dirs []string
	protectAbs, _ := filepath.Abs(protectDir)
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == root {
			return nil
		}
		if protectAbs != "" && (strings.EqualFold(p, protectAbs) || strings.HasPrefix(strings.ToLower(p), strings.ToLower(protectAbs)+string(os.PathSeparator))) {
			return filepath.SkipDir
		}
		lower := strings.ToLower(d.Name())
		if lower == ".cad_organizer_history" || lower == ".git" {
			return filepath.SkipDir
		}
		dirs = append(dirs, p)
		return nil
	})
	// Sort deepest first
	sort.Slice(dirs, func(i, j int) bool {
		return len(dirs[i]) > len(dirs[j])
	})
	removed := 0
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		if len(entries) == 0 {
			if os.Remove(d) == nil {
				removed++
			}
			continue
		}
		// Treat a folder that contains ONLY our custom unclassified icon metadata as empty.
		onlyIconMeta := true
		for _, e := range entries {
			if e.IsDir() {
				onlyIconMeta = false
				break
			}
			ln := strings.ToLower(e.Name())
			if ln != "desktop.ini" && ln != unclassifiedIconFileName {
				onlyIconMeta = false
				break
			}
		}
		if onlyIconMeta {
			iniPath := filepath.Join(d, "desktop.ini")
			icoPath := filepath.Join(d, unclassifiedIconFileName)
			clearFileAttrs(iniPath)
			clearFileAttrs(icoPath)
			clearFileAttrs(d)
			_ = os.Remove(iniPath)
			_ = os.Remove(icoPath)
			if os.Remove(d) == nil {
				removed++
			}
		}
	}
	return removed
}
