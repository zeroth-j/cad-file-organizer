package organizer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	// Matches 20240115, 2024-01-15, 2024_01_15, 2024.01.15
	reFullDate = regexp.MustCompile(`(?:^|[^0-9])(20[0-3][0-9])[-_.]?(0[1-9]|1[0-2])[-_.]?(0[1-9]|[12][0-9]|3[01])(?:[^0-9]|$)`)
	// Matches 2024-01, 2024_01, 202401
	reYearMonth = regexp.MustCompile(`(?:^|[^0-9])(20[0-3][0-9])[-_.](0[1-9]|1[0-2])(?:[^0-9]|$)`)
	// Matches Creo/ProE trail files like trail.txt.12
	reCreoTrail = regexp.MustCompile(`(?i)^trail\.txt\.\d+$`)
	// Matches SolidWorks / Office lock files
	reTempPrefix = regexp.MustCompile(`^(~\$|~)`)
	// Windows forbidden characters in folder names
	reBadWinChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
)

// Scan builds a complete dry-run organizing plan without modifying any files.
func Scan(cfg Config) (*ScanResult, error) {
	start := time.Now()
	src := strings.TrimSpace(cfg.SourceDir)
	if src == "" {
		return nil, fmt.Errorf("원본 폴더 경로를 입력하거나 선택해 주세요.")
	}
	srcAbs, err := filepath.Abs(src)
	if err != nil {
		return nil, fmt.Errorf("원본 폴더 경로 확인 실패: %w", err)
	}
	info, err := os.Stat(srcAbs)
	if err != nil {
		return nil, fmt.Errorf("원본 폴더에 접근할 수 없습니다: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("원본 경로가 폴더가 아닙니다: %s", srcAbs)
	}

	tgt := strings.TrimSpace(cfg.TargetDir)
	if tgt == "" {
		tgt = srcAbs
	}
	tgtAbs, err := filepath.Abs(tgt)
	if err != nil {
		return nil, fmt.Errorf("대상 폴더 경로 확인 실패: %w", err)
	}

	cfg.SourceDir = srcAbs
	cfg.TargetDir = tgtAbs
	if cfg.UnknownVendor == "" {
		cfg.UnknownVendor = "미분류_업체"
	}
	if cfg.DateFormat == "" {
		cfg.DateFormat = "YYYY-MM"
	}
	if cfg.DateSource == "" {
		cfg.DateSource = "filename_or_mod"
	}
	if cfg.ConflictPolicy == "" {
		cfg.ConflictPolicy = "rename"
	}
	if cfg.DupeKeep == "" {
		cfg.DupeKeep = "newest"
	}
	if cfg.DupeAction == "" {
		cfg.DupeAction = "quarantine"
	}
	if cfg.DummyAction == "" {
		cfg.DummyAction = "quarantine"
	}

	excludeSet := make(map[string]bool)
	for _, d := range cfg.ExcludeDirs {
		d = strings.ToLower(strings.TrimSpace(d))
		if d != "" {
			excludeSet[d] = true
		}
	}
	// Always exclude quarantine directory if inside source
	quarantineDir := resolveQuarantineDir(cfg)
	quarantineAbs, _ := filepath.Abs(quarantineDir)

	type candidate struct {
		path    string
		relPath string
		name    string
		ext     string
		size    int64
		modTime time.Time
		isDummy bool
		reason  string
	}

	var candidates []candidate
	var warnings []string

	err = filepath.WalkDir(srcAbs, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			warnings = append(warnings, fmt.Sprintf("접근 오류: %s (%v)", p, walkErr))
			return nil
		}
		if p == srcAbs {
			return nil
		}
		name := d.Name()
		lowerName := strings.ToLower(name)

		if d.IsDir() {
			if !cfg.IncludeSubdirs {
				return filepath.SkipDir
			}
			if excludeSet[lowerName] {
				return filepath.SkipDir
			}
			if quarantineAbs != "" && strings.EqualFold(p, quarantineAbs) {
				return filepath.SkipDir
			}
			if cfg.IgnoreHidden && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			// Skip organizer's own history folder
			if lowerName == ".cad_organizer_history" {
				return filepath.SkipDir
			}
			return nil
		}

		// Skip organizer's own config/executable/manifest files if user picked current dir
		if lowerName == "config.json" || lowerName == "cadfileorganizer.exe" || lowerName == unclassifiedIconFileName {
			return nil
		}
		// Skip desktop.ini generated inside the unclassified vendor folder for its custom orange icon
		if lowerName == "desktop.ini" && strings.EqualFold(filepath.Base(filepath.Dir(p)), cfg.UnknownVendor) {
			return nil
		}
		if cfg.IgnoreHidden && strings.HasPrefix(name, ".") && !cfg.DummyOSJunk {
			return nil
		}

		fi, statErr := d.Info()
		if statErr != nil {
			warnings = append(warnings, fmt.Sprintf("파일 정보 읽기 실패: %s (%v)", p, statErr))
			return nil
		}
		rel, _ := filepath.Rel(srcAbs, p)
		ext := strings.ToLower(filepath.Ext(name))

		isDummy, dummyReason := false, ""
		if cfg.DetectDummy {
			isDummy, dummyReason = checkDummy(name, ext, fi.Size(), cfg)
		}

		candidates = append(candidates, candidate{
			path:    p,
			relPath: rel,
			name:    name,
			ext:     ext,
			size:    fi.Size(),
			modTime: fi.ModTime(),
			isDummy: isDummy,
			reason:  dummyReason,
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("폴더 스캔 중 오류: %w", err)
	}

	// Phase 2: Duplicate detection (only on non-dummy files)
	dupeInfo := make(map[string]struct {
		hash     string
		keepPath string
		reason   string
	})
	if cfg.DetectDupes {
		bySize := make(map[int64][]candidate)
		for _, c := range candidates {
			if c.isDummy {
				continue
			}
			minB := cfg.DupeMinBytes
			if minB < 1 {
				minB = 1
			}
			if c.size < minB {
				continue
			}
			bySize[c.size] = append(bySize[c.size], c)
		}
		for _, group := range bySize {
			if len(group) < 2 {
				continue
			}
			byHash := make(map[string][]candidate)
			for _, c := range group {
				h, hErr := hashFileSHA256(c.path)
				if hErr != nil {
					warnings = append(warnings, fmt.Sprintf("해시 계산 실패: %s (%v)", c.path, hErr))
					continue
				}
				byHash[h] = append(byHash[h], c)
			}
			for h, same := range byHash {
				if len(same) < 2 {
					continue
				}
				sort.SliceStable(same, func(i, j int) bool {
					return compareKeepPriority(same[i].path, same[i].modTime, same[j].path, same[j].modTime, cfg.DupeKeep)
				})
				keeper := same[0]
				for _, dup := range same[1:] {
					keepLabel := filepath.Base(keeper.path)
					reason := fmt.Sprintf("내용 동일(SHA-256) · 유지: %s", keepLabel)
					dupeInfo[dup.path] = struct {
						hash     string
						keepPath string
						reason   string
					}{
						hash:     h,
						keepPath: keeper.path,
						reason:   reason,
					}
				}
			}
		}
	}

	// Phase 3: Build plan items and resolve target paths + collisions
	items := make([]PlanItem, 0, len(candidates))
	usedTargets := make(map[string]bool)
	summary := ScanSummary{}

	for idx, c := range candidates {
		summary.TotalFiles++
		summary.TotalBytes += c.size

		vendor := detectVendor(c.name, c.relPath, cfg)
		category := ClassifyCategory(c.ext)
		dateVal := resolveDate(c.name, c.modTime, cfg.DateSource)
		dateBucket := formatDateBucket(dateVal, cfg.DateFormat)

		item := PlanItem{
			ID:            fmt.Sprintf("item-%d", idx+1),
			Selected:      true,
			SourcePath:    c.path,
			RelSourcePath: c.relPath,
			FileName:      c.name,
			Extension:     c.ext,
			Size:          c.size,
			ModTime:       c.modTime,
			Vendor:        vendor,
			Category:      category,
			DateBucket:    dateBucket,
		}

		if c.isDummy {
			item.Type = ItemDummy
			item.Reason = c.reason
			summary.DummyCount++
			summary.DummyBytes += c.size
			summary.ReclaimBytes += c.size
			items = append(items, item)
			continue
		}

		if d, isDupe := dupeInfo[c.path]; isDupe {
			item.Type = ItemDuplicate
			item.Hash = d.hash
			item.KeepPath = d.keepPath
			item.Reason = d.reason
			summary.DuplicateCount++
			summary.DuplicateBytes += c.size
			summary.ReclaimBytes += c.size
			items = append(items, item)
			continue
		}

		targetPath := buildTargetPath(cfg, c.relPath, c.name, c.ext, vendor, category, dateBucket)
		targetKey := strings.ToLower(targetPath)

		if strings.EqualFold(filepath.Clean(targetPath), filepath.Clean(c.path)) {
			item.Type = ItemSkip
			item.Selected = false
			item.TargetPath = targetPath
			relTgt, _ := filepath.Rel(tgtAbs, targetPath)
			item.RelTargetPath = relTgt
			item.Reason = "이미 정리된 위치"
			usedTargets[targetKey] = true
			summary.SkipCount++
			items = append(items, item)
			continue
		}

		// Handle filename collisions within the plan or existing files on disk
		resolvedTarget, skipped, note := resolveCollision(targetPath, c.path, usedTargets, cfg.ConflictPolicy)
		if skipped {
			item.Type = ItemSkip
			item.Selected = false
			item.TargetPath = targetPath
			relTgt, _ := filepath.Rel(tgtAbs, targetPath)
			item.RelTargetPath = relTgt
			item.Reason = note
			summary.SkipCount++
			items = append(items, item)
			continue
		}

		usedTargets[strings.ToLower(resolvedTarget)] = true
		item.Type = ItemMove
		item.TargetPath = resolvedTarget
		relTgt, _ := filepath.Rel(tgtAbs, resolvedTarget)
		item.RelTargetPath = relTgt
		if note != "" {
			item.Reason = note
		} else {
			item.Reason = buildRuleSummary(vendor, dateBucket, category, cfg.RuleOrder)
		}
		summary.MoveCount++
		summary.MoveBytes += c.size
		items = append(items, item)
	}

	summary.ErrorCount = len(warnings)
	summary.ScanDurationMs = time.Since(start).Milliseconds()

	return &ScanResult{
		ScanID:   fmt.Sprintf("scan-%d", time.Now().UnixNano()),
		Config:   cfg,
		Summary:  summary,
		Items:    items,
		Warnings: warnings,
	}, nil
}

func resolveQuarantineDir(cfg Config) string {
	if strings.TrimSpace(cfg.QuarantineDir) != "" {
		return strings.TrimSpace(cfg.QuarantineDir)
	}
	return filepath.Join(cfg.TargetDir, "_정리보관함")
}

func compareKeepPriority(pathA string, modA time.Time, pathB string, modB time.Time, rule string) bool {
	switch rule {
	case "oldest":
		if !modA.Equal(modB) {
			return modA.Before(modB)
		}
		return len(pathA) < len(pathB)
	case "shortest_path":
		if len(pathA) != len(pathB) {
			return len(pathA) < len(pathB)
		}
		return modA.After(modB)
	default: // "newest"
		if !modA.Equal(modB) {
			return modA.After(modB)
		}
		return len(pathA) < len(pathB)
	}
}

func checkDummy(name, ext string, size int64, cfg Config) (bool, string) {
	lower := strings.ToLower(name)

	// Custom glob rules first
	for _, g := range cfg.DummyCustomGlob {
		g = strings.ToLower(strings.TrimSpace(g))
		if g == "" {
			continue
		}
		if ok, _ := path.Match(g, lower); ok {
			return true, fmt.Sprintf("사용자 지정 더미 패턴 (%s)", g)
		}
	}

	if cfg.DummyZeroByte && size == 0 {
		return true, "빈 파일 (0 Byte)"
	}

	if cfg.DummyOSJunk {
		switch lower {
		case "thumbs.db", "desktop.ini", ".ds_store", "ehthumbs.db", "ehthumbs_vista.db":
			return true, "OS 자동 생성 임시/캐시 파일"
		}
	}

	if cfg.DummyTempLock {
		if reTempPrefix.MatchString(name) {
			return true, "임시/잠금 파일 (~$ 또는 ~ 접두사)"
		}
		switch ext {
		case ".tmp", ".temp", ".swp", ".swo", ".lck", ".lock", ".dmp", ".crdownload", ".part":
			return true, fmt.Sprintf("임시/잠금 파일 (%s)", ext)
		}
	}

	if cfg.DummyCADBackup {
		switch ext {
		case ".bak", ".old", ".dwl", ".dwl2", ".ac$", ".sv$", ".autosave":
			return true, fmt.Sprintf("CAD 백업/잠금 파일 (%s)", ext)
		}
		if lower == "plot.log" || lower == "acad.err" || lower == "hardcopy.log" {
			return true, "CAD 로그/오류 파일"
		}
		if reCreoTrail.MatchString(name) {
			return true, "Creo trail 로그 파일"
		}
		if strings.HasSuffix(lower, ".sldprt.bak") || strings.HasSuffix(lower, ".sldasm.bak") {
			return true, "SolidWorks 백업 파일"
		}
	}

	if cfg.DummyCAEInterim {
		switch ext {
		case ".err", ".log", ".out", ".sta", ".msg", ".abq", ".mdl", ".stt", ".res_bak", ".lck", ".f04", ".f06", ".scr":
			return true, fmt.Sprintf("CAE 해석 중간/로그 파일 (%s)", ext)
		}
	}

	return false, ""
}

func vendorTopSubdirEnabled(cfg Config) bool {
	return cfg.VendorFromTopSubdir == nil || *cfg.VendorFromTopSubdir
}

func detectVendor(fileName, relPath string, cfg Config) string {
	// 1) Highest priority: first subfolder directly under SourceDir (handles SMEs and ambiguous names like 현대일렉트릭/현대로템).
	if vendorTopSubdirEnabled(cfg) {
		parts := strings.Split(filepath.ToSlash(relPath), "/")
		if len(parts) >= 2 {
			if topDir := sanitizeFolderName(parts[0]); topDir != "" {
				return topDir
			}
		}
	}

	// 2) Fallback: keyword matching rules (for files directly in SourceDir root or when top-subdir mode is disabled).
	targetText := strings.ToLower(fileName)
	if cfg.VendorFromPath {
		targetText = strings.ToLower(relPath)
	}
	for _, vr := range cfg.VendorRules {
		vName := sanitizeFolderName(vr.Name)
		if vName == "" {
			continue
		}
		for _, kw := range vr.Keywords {
			k := strings.ToLower(strings.TrimSpace(kw))
			if k != "" && strings.Contains(targetText, k) {
				return vName
			}
		}
	}
	return sanitizeFolderName(cfg.UnknownVendor)
}

func resolveDate(fileName string, modTime time.Time, source string) time.Time {
	if source == "filename_or_mod" {
		if m := reFullDate.FindStringSubmatch(fileName); len(m) == 4 {
			y, _ := strconv.Atoi(m[1])
			mo, _ := strconv.Atoi(m[2])
			d, _ := strconv.Atoi(m[3])
			if t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.Local); t.Year() == y && int(t.Month()) == mo && t.Day() == d {
				return t
			}
		}
		if m := reYearMonth.FindStringSubmatch(fileName); len(m) == 3 {
			y, _ := strconv.Atoi(m[1])
			mo, _ := strconv.Atoi(m[2])
			return time.Date(y, time.Month(mo), 1, 0, 0, 0, 0, time.Local)
		}
	}
	return modTime
}

func formatDateBucket(t time.Time, fmtStr string) string {
	switch fmtStr {
	case "YYYY":
		return t.Format("2006")
	case "YYYY/MM":
		return filepath.Join(t.Format("2006"), t.Format("01"))
	case "YYYY-MM-DD":
		return t.Format("2006-01-02")
	default: // "YYYY-MM"
		return t.Format("2006-01")
	}
}

func buildTargetPath(cfg Config, relSource, fileName, ext, vendor, category, dateBucket string) string {
	hasVendorRule := false
	for _, r := range cfg.RuleOrder {
		if r == "vendor" {
			hasVendorRule = true
			break
		}
	}

	parts := []string{cfg.TargetDir}
	for _, r := range cfg.RuleOrder {
		switch r {
		case "vendor":
			if vendor != "" {
				parts = append(parts, vendor)
			}
		case "date":
			if dateBucket != "" {
				// dateBucket might contain a path separator for YYYY/MM
				for _, seg := range strings.Split(filepath.ToSlash(dateBucket), "/") {
					if seg != "" {
						parts = append(parts, sanitizeFolderName(seg))
					}
				}
			}
		case "category":
			if category != "" {
				parts = append(parts, sanitizeFolderName(category))
			}
		case "extension":
			extFolder := strings.ToUpper(strings.TrimPrefix(ext, "."))
			if extFolder == "" {
				extFolder = "확장자없음"
			}
			parts = append(parts, sanitizeFolderName(extFolder))
		case "source_folder":
			dir := filepath.Dir(relSource)
			if dir != "." && dir != "" {
				segs := strings.Split(filepath.ToSlash(dir), "/")
				// Avoid repeating the vendor folder name when the vendor rule is already active.
				if hasVendorRule && vendor != "" && len(segs) > 0 && strings.EqualFold(sanitizeFolderName(segs[0]), vendor) {
					segs = segs[1:]
				}
				for _, seg := range segs {
					if seg != "" {
						parts = append(parts, sanitizeFolderName(seg))
					}
				}
			}
		}
	}
	parts = append(parts, fileName)
	return filepath.Join(parts...)
}

func buildRuleSummary(vendor, dateBucket, category string, order []RuleKey) string {
	var parts []string
	for _, r := range order {
		switch r {
		case "vendor":
			parts = append(parts, vendor)
		case "date":
			parts = append(parts, strings.ReplaceAll(filepath.ToSlash(dateBucket), "/", "-"))
		case "category":
			parts = append(parts, category)
		case "extension":
			parts = append(parts, "확장자별")
		case "source_folder":
			parts = append(parts, "원본폴더")
		}
	}
	if len(parts) == 0 {
		return "기본 이동"
	}
	return strings.Join(parts, " / ")
}

func resolveCollision(targetPath, sourcePath string, used map[string]bool, policy string) (resolved string, skipped bool, note string) {
	exists := func(p string) bool {
		if used[strings.ToLower(p)] {
			return true
		}
		if strings.EqualFold(filepath.Clean(p), filepath.Clean(sourcePath)) {
			return false
		}
		_, err := os.Stat(p)
		return err == nil
	}

	if !exists(targetPath) {
		return targetPath, false, ""
	}

	switch policy {
	case "skip":
		return targetPath, true, "대상 경로에 동일 파일명 존재 (건너뜀)"
	case "overwrite":
		return targetPath, false, "동일 파일명 덮어쓰기 예정"
	default: // "rename"
		dir := filepath.Dir(targetPath)
		ext := filepath.Ext(targetPath)
		base := strings.TrimSuffix(filepath.Base(targetPath), ext)
		for i := 1; i < 10000; i++ {
			cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
			if !exists(cand) {
				return cand, false, fmt.Sprintf("이름 충돌 자동 변경 → (%d)", i)
			}
		}
		return targetPath, true, "이름 충돌 해결 한도 초과 (건너뜀)"
	}
}

func sanitizeFolderName(s string) string {
	s = strings.TrimSpace(s)
	s = reBadWinChars.ReplaceAllString(s, "_")
	s = strings.TrimRight(s, ". ")
	return s
}

func hashFileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
