package organizer

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// AppDataDir returns the directory next to the running executable where config and history are saved.
func AppDataDir() string {
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		// Avoid writing next to go test temp binaries if possible; normal exe runs write beside itself.
		if dir != "" && dir != "." {
			return dir
		}
	}
	cwd, err := os.Getwd()
	if err == nil {
		return cwd
	}
	return "."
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
