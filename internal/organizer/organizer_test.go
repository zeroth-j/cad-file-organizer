package organizer

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanExecuteAndUndo(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	dst := filepath.Join(tmp, "dst")

	older := time.Date(2025, 3, 10, 9, 0, 0, 0, time.Local)
	newer := time.Date(2026, 11, 20, 14, 0, 0, 0, time.Local)

	// CAD file matching Hyundai + filename date 20250412
	writeFile(t, filepath.Join(src, "misc", "HMC_bracket_20250412.step"), "STEP-DATA-UNIQUE-1", older)
	// CAM file matching Samsung via parent folder
	writeFile(t, filepath.Join(src, "삼성전자_지그", "roughing.nc"), "G01 X10 Y20 Z-5", newer)
	// CAE file (no vendor match -> 미분류_업체)
	writeFile(t, filepath.Join(src, "analysis.odb"), "CAE-RESULT-DATA", newer)
	// Duplicate pair (same content, older vs newer)
	writeFile(t, filepath.Join(src, "dup", "part_old.stl"), "IDENTICAL-MESH-CONTENT", older)
	writeFile(t, filepath.Join(src, "dup", "part_new.stl"), "IDENTICAL-MESH-CONTENT", newer)
	// Dummy files
	writeFile(t, filepath.Join(src, "empty.step"), "", newer)
	writeFile(t, filepath.Join(src, "~$assembly.sldasm"), "lock", newer)
	writeFile(t, filepath.Join(src, "plan.bak"), "backup", newer)
	writeFile(t, filepath.Join(src, "Thumbs.db"), "cache", newer)

	cfg := DefaultConfig()
	cfg.SourceDir = src
	cfg.TargetDir = dst
	cfg.RuleOrder = []RuleKey{"vendor", "date", "category"}
	cfg.DateSource = "filename_or_mod"
	cfg.DateFormat = "YYYY-MM"
	cfg.DupeKeep = "newest"
	cfg.DupeAction = "quarantine"
	cfg.DummyAction = "quarantine"
	// Test keyword matching mode explicitly when top-level subfolder priority is disabled.
	cfg.VendorFromTopSubdir = boolPtr(false)

	res, err := Scan(cfg)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	if res.Summary.TotalFiles != 9 {
		t.Fatalf("expected 9 total files, got %d", res.Summary.TotalFiles)
	}
	if res.Summary.DummyCount != 4 {
		t.Fatalf("expected 4 dummy files, got %d", res.Summary.DummyCount)
	}
	if res.Summary.DuplicateCount != 1 {
		t.Fatalf("expected 1 duplicate file, got %d", res.Summary.DuplicateCount)
	}
	if res.Summary.MoveCount != 4 {
		t.Fatalf("expected 4 move items, got %d", res.Summary.MoveCount)
	}

	byName := make(map[string]PlanItem)
	for _, it := range res.Items {
		byName[it.FileName] = it
	}

	hmc := byName["HMC_bracket_20250412.step"]
	wantHMC := filepath.Join("현대자동차", "2025-04", "CAD", "HMC_bracket_20250412.step")
	if hmc.RelTargetPath != wantHMC {
		t.Errorf("HMC target mismatch: got %q, want %q", hmc.RelTargetPath, wantHMC)
	}

	sec := byName["roughing.nc"]
	wantSEC := filepath.Join("삼성전자", "2026-11", "CAM", "roughing.nc")
	if sec.RelTargetPath != wantSEC {
		t.Errorf("Samsung CAM target mismatch: got %q, want %q", sec.RelTargetPath, wantSEC)
	}

	cae := byName["analysis.odb"]
	wantCAE := filepath.Join("미분류_업체", "2026-11", "CAE", "analysis.odb")
	if cae.RelTargetPath != wantCAE {
		t.Errorf("CAE target mismatch: got %q, want %q", cae.RelTargetPath, wantCAE)
	}

	if byName["part_old.stl"].Type != ItemDuplicate {
		t.Errorf("expected part_old.stl to be marked duplicate, got %s", byName["part_old.stl"].Type)
	}
	if byName["part_new.stl"].Type != ItemMove {
		t.Errorf("expected part_new.stl to be kept and moved, got %s", byName["part_new.stl"].Type)
	}

	// Execute move + quarantine
	manifest, err := Execute(ExecuteRequest{
		Mode:          "move",
		DupeAction:    "quarantine",
		DummyAction:   "quarantine",
		QuarantineDir: filepath.Join(dst, "_정리보관함"),
		Conflict:      "rename",
		CleanEmptyDir: true,
		SourceDir:     src,
		TargetDir:     dst,
		Items:         res.Items,
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if manifest.SuccessCount != 9 || manifest.FailCount != 0 {
		t.Fatalf("unexpected manifest counts: success=%d fail=%d", manifest.SuccessCount, manifest.FailCount)
	}
	if _, err := os.Stat(filepath.Join(dst, wantHMC)); err != nil {
		t.Fatalf("expected organized file missing: %v", err)
	}

	// Undo the run and ensure original file is restored
	undoRes, err := UndoRun(manifest.RunID)
	if err != nil {
		t.Fatalf("UndoRun failed: %v", err)
	}
	if undoRes.RestoredCount != 9 || undoRes.FailCount != 0 {
		t.Fatalf("unexpected undo counts: restored=%d fail=%d", undoRes.RestoredCount, undoRes.FailCount)
	}
	if _, err := os.Stat(filepath.Join(src, "misc", "HMC_bracket_20250412.step")); err != nil {
		t.Fatalf("expected restored original file missing: %v", err)
	}

	// Clean up test manifest so we don't leave test data behind
	_ = os.Remove(filepath.Join(HistoryDir(), manifest.RunID+".json"))
}

func TestVendorFromTopSubdirPriority(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	dst := filepath.Join(tmp, "dst")
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)

	writeFile(t, filepath.Join(src, "현대일렉트릭", "2026", "bracket.step"), "HE-1", ts)
	writeFile(t, filepath.Join(src, "현대로템", "frame.dwg"), "HR-1", ts)
	writeFile(t, filepath.Join(src, "(주)대한정밀", "housing.prt"), "DH-1", ts)
	writeFile(t, filepath.Join(src, "HMC_root_part.step"), "ROOT-HMC", ts)
	writeFile(t, filepath.Join(src, "unclassified.step"), "ROOT-UNK", ts)

	cfg := DefaultConfig()
	cfg.SourceDir = src
	cfg.TargetDir = dst
	cfg.RuleOrder = []RuleKey{"vendor", "category"}

	res, err := Scan(cfg)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	byName := make(map[string]PlanItem)
	for _, it := range res.Items {
		byName[it.FileName] = it
	}

	cases := map[string]string{
		"bracket.step":      "현대일렉트릭",
		"frame.dwg":         "현대로템",
		"housing.prt":       "(주)대한정밀",
		"HMC_root_part.step": "현대자동차",
		"unclassified.step": "미분류_업체",
	}
	for fileName, wantVendor := range cases {
		if got := byName[fileName].Vendor; got != wantVendor {
			t.Errorf("%s: got vendor %q, want %q", fileName, got, wantVendor)
		}
	}
}

func TestUnclassifiedIconAndEmptyDirCleanup(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	dst := filepath.Join(tmp, "dst")
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)

	writeFile(t, filepath.Join(src, "unknown_part.step"), "DATA-123", ts)
	// Pre-create an empty stale folder inside dst to verify TargetDir cleanup.
	staleDir := filepath.Join(dst, "미분류_업체", "2024-02", "CAD")
	if err := os.MkdirAll(staleDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	cfg.SourceDir = src
	cfg.TargetDir = dst
	cfg.RuleOrder = []RuleKey{"vendor", "date", "category"}
	res, err := Scan(cfg)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	manifest, err := Execute(ExecuteRequest{
		Mode:          "move",
		DupeAction:    "quarantine",
		DummyAction:   "quarantine",
		Conflict:      "rename",
		CleanEmptyDir: true,
		SourceDir:     src,
		TargetDir:     dst,
		UnknownVendor: cfg.UnknownVendor,
		Items:         res.Items,
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	defer func() { _ = os.Remove(filepath.Join(HistoryDir(), manifest.RunID+".json")) }()

	// Empty stale folder in targetDir must be removed.
	if _, err := os.Stat(filepath.Join(dst, "미분류_업체", "2024-02")); !os.IsNotExist(err) {
		t.Fatalf("expected stale empty folder 2024-02 to be removed")
	}

	// Custom orange folder icon files must be applied inside 미분류_업체.
	unclassDir := filepath.Join(dst, "미분류_업체")
	if _, err := os.Stat(filepath.Join(unclassDir, "desktop.ini")); err != nil {
		t.Fatalf("expected desktop.ini in unclassified folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(unclassDir, unclassifiedIconFileName)); err != nil {
		t.Fatalf("expected icon file in unclassified folder: %v", err)
	}

	// Undo should restore the file and cleanly remove 미분류_업체 including icon metadata.
	if _, err := UndoRun(manifest.RunID); err != nil {
		t.Fatalf("UndoRun failed: %v", err)
	}
	if _, err := os.Stat(unclassDir); !os.IsNotExist(err) {
		t.Fatalf("expected unclassified folder to be completely removed on Undo")
	}
}

func TestNoDuplicateVendorInSourceFolder(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	dst := filepath.Join(tmp, "dst")
	ts := time.Date(2026, 3, 30, 10, 35, 0, 0, time.Local)

	writeFile(t, filepath.Join(src, "현대", "HK-D26-518-2.STEP"), "STEP-1", ts)
	writeFile(t, filepath.Join(src, "현대", "도면수정본", "bracket.dwg"), "DWG-1", ts)

	cfg := DefaultConfig()
	cfg.SourceDir = src
	cfg.TargetDir = dst
	cfg.RuleOrder = []RuleKey{"vendor", "date", "category", "extension", "source_folder"}
	cfg.DateFormat = "YYYY-MM"

	res, err := Scan(cfg)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	byName := make(map[string]PlanItem)
	for _, it := range res.Items {
		byName[it.FileName] = it
	}

	want1 := filepath.Join("현대", "2026-03", "CAD", "STEP", "HK-D26-518-2.STEP")
	if got := byName["HK-D26-518-2.STEP"].RelTargetPath; got != want1 {
		t.Errorf("unexpected target path for direct vendor child: got %q, want %q", got, want1)
	}

	want2 := filepath.Join("현대", "2026-03", "CAD", "DWG", "도면수정본", "bracket.dwg")
	if got := byName["bracket.dwg"].RelTargetPath; got != want2 {
		t.Errorf("unexpected target path for nested subfolder: got %q, want %q", got, want2)
	}
}

func TestImageCategoryExtensions(t *testing.T) {
	exts := []string{
		".png", ".jpg", ".jpeg", ".jfif", ".bmp", ".gif",
		".tif", ".tiff", ".webp", ".svg", ".heic", ".heif",
		".avif", ".ico", ".psd", ".ai", ".eps", ".emf", ".wmf",
		".tga", ".raw", ".dng", ".cr2", ".nef", ".arw", ".exr", ".hdr",
	}
	for _, ext := range exts {
		if got := ClassifyCategory(ext); got != "이미지" {
			t.Errorf("ClassifyCategory(%q) = %q, want %q", ext, got, "이미지")
		}
	}
}
