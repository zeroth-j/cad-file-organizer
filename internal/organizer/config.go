package organizer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// isDirWritable checks whether the current user can create and remove a temporary file inside dir.
func isDirWritable(dir string) bool {
	if dir == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".cad_org_write_test_*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// AppDataDir returns the directory where config.json and history manifests are saved.
// In portable mode (writable exe folder), it stores data next to the executable.
// When installed under a read-only location such as C:\Program Files, it falls back to %AppData%\CADFileOrganizer.
func AppDataDir() string {
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		if dir != "" && dir != "." && isDirWritable(dir) {
			return dir
		}
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		appDir := filepath.Join(cfgDir, "CADFileOrganizer")
		if os.MkdirAll(appDir, 0o755) == nil {
			return appDir
		}
	}
	cwd, err := os.Getwd()
	if err == nil {
		return cwd
	}
	return "."
}

// FindManualPath locates the newest bundled PDF user manual next to the executable or in ../docs.
func FindManualPath() (string, bool) {
	var searchDirs []string
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		searchDirs = append(searchDirs, exeDir, filepath.Join(exeDir, "docs"), filepath.Join(exeDir, "..", "docs"))
	}
	if cwd, err := os.Getwd(); err == nil {
		searchDirs = append(searchDirs, cwd, filepath.Join(cwd, "docs"))
	}

	seen := make(map[string]bool)
	for _, dir := range searchDirs {
		abs, err := filepath.Abs(dir)
		if err != nil || seen[strings.ToLower(abs)] {
			continue
		}
		seen[strings.ToLower(abs)] = true

		// Exact canonical filename (installed via Setup.exe)
		canonical := filepath.Join(abs, "CADFileOrganizer_Manual.pdf")
		if _, err := os.Stat(canonical); err == nil {
			return canonical, true
		}

		// Versioned manual filename (e.g. CADFileOrganizer_v1.4.0_Manual.pdf), pick latest lexicographically
		matches, _ := filepath.Glob(filepath.Join(abs, "CADFileOrganizer*_Manual.pdf"))
		if len(matches) > 0 {
			sort.Strings(matches)
			return matches[len(matches)-1], true
		}
	}
	return "", false
}

// ConfigPath returns the full path to config.json.
func ConfigPath() string {
	return filepath.Join(AppDataDir(), "config.json")
}

// HistoryDir returns the folder where undo manifests are stored.
func HistoryDir() string {
	return filepath.Join(AppDataDir(), ".cad_organizer_history")
}

// LoadConfig reads config.json or returns DefaultConfig if not present.
func LoadConfig() Config {
	def := DefaultConfig()
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		return def
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return def
	}
	// Fill sensible defaults if fields are missing
	if cfg.Mode != "move" && cfg.Mode != "copy" {
		cfg.Mode = "move"
	}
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
	if cfg.DupeAction != "quarantine" && cfg.DupeAction != "delete" {
		cfg.DupeAction = "quarantine"
	}
	if cfg.DummyAction != "quarantine" && cfg.DummyAction != "delete" {
		cfg.DummyAction = "quarantine"
	}
	if len(cfg.RuleOrder) == 0 {
		cfg.RuleOrder = def.RuleOrder
	}
	return cfg
}

// SaveConfig writes cfg to config.json, preserving existing window bounds if omitted.
func SaveConfig(cfg Config) error {
	if cfg.Window == nil {
		prev := LoadConfig()
		if prev.Window != nil {
			cfg.Window = prev.Window
		}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigPath(), data, 0o644)
}

// SaveWindowBounds updates only the saved window position and size in config.json.
func SaveWindowBounds(wb WindowBounds) error {
	if wb.Width < 400 || wb.Height < 300 {
		return nil
	}
	wb.Saved = true
	cfg := LoadConfig()
	cfg.Window = &wb
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigPath(), data, 0o644)
}
