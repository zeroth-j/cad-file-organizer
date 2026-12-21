package organizer

import "time"

// VendorRule maps a vendor folder name to matching keywords (case-insensitive substring match).
type VendorRule struct {
	Name     string   `json:"name"`
	Keywords []string `json:"keywords"`
}

// RuleKey identifies a folder hierarchy level in the organization path.
// Valid values: "vendor", "date", "category", "extension", "source_folder".
type RuleKey string

// WindowBounds stores the last known app window position and size in screen pixels.
type WindowBounds struct {
	X      int  `json:"x"`
	Y      int  `json:"y"`
	Width  int  `json:"width"`
	Height int  `json:"height"`
	Saved  bool `json:"saved"`
}

// Config holds user-editable organizing preferences, persisted to config.json.
type Config struct {
	SourceDir       string        `json:"sourceDir"`
	TargetDir       string        `json:"targetDir"`
	Mode            string        `json:"mode"`            // "move" or "copy"
	Window          *WindowBounds `json:"window,omitempty"`
	RuleOrder       []RuleKey    `json:"ruleOrder"`       // ordered active levels
	DateSource      string       `json:"dateSource"`      // "filename_or_mod", "modified", "created"
	DateFormat      string       `json:"dateFormat"`      // "YYYY", "YYYY-MM", "YYYY/MM", "YYYY-MM-DD"
	UnknownVendor   string       `json:"unknownVendor"`   // folder name when no vendor matches (e.g. "미분류_업체")
	ConflictPolicy  string       `json:"conflictPolicy"`  // "rename", "skip", "overwrite"
	IncludeSubdirs  bool         `json:"includeSubdirs"`
	IgnoreHidden    bool         `json:"ignoreHidden"`
	ExcludeDirs     []string     `json:"excludeDirs"`
	VendorRules         []VendorRule `json:"vendorRules"`
	VendorFromTopSubdir *bool        `json:"vendorFromTopSubdir,omitempty"` // treat first subfolder under sourceDir as vendor name before keyword rules
	VendorFromPath      bool         `json:"vendorFromPath"`                // match vendor keywords against parent folder path too
	DetectDupes     bool         `json:"detectDupes"`
	DupeKeep        string       `json:"dupeKeep"`        // "newest", "oldest", "shortest_path"
	DupeMinBytes    int64        `json:"dupeMinBytes"`    // ignore tiny files for dupe hashing if needed
	DupeAction      string       `json:"dupeAction"`      // "quarantine", "delete"
	DetectDummy     bool         `json:"detectDummy"`
	DummyZeroByte   bool         `json:"dummyZeroByte"`
	DummyTempLock   bool         `json:"dummyTempLock"`
	DummyCADBackup  bool         `json:"dummyCadBackup"`
	DummyCAEInterim bool         `json:"dummyCaeInterim"`
	DummyOSJunk     bool         `json:"dummyOsJunk"`
	DummyCustomGlob []string     `json:"dummyCustomGlob"`
	DummyAction     string       `json:"dummyAction"`     // "quarantine", "delete"
	QuarantineDir   string       `json:"quarantineDir"`   // optional override; defaults to <targetDir>/_정리보관함
}

// PlanItemType classifies what action a scanned file will undergo.
type PlanItemType string

const (
	ItemMove      PlanItemType = "move"
	ItemDuplicate PlanItemType = "duplicate"
	ItemDummy     PlanItemType = "dummy"
	ItemSkip      PlanItemType = "skip"
)

// PlanItem represents one file decision in a dry-run scan.
type PlanItem struct {
	ID            string       `json:"id"`
	Type          PlanItemType `json:"type"`
	Selected      bool         `json:"selected"`
	SourcePath    string       `json:"sourcePath"`
	RelSourcePath string       `json:"relSourcePath"`
	TargetPath    string       `json:"targetPath,omitempty"`
	RelTargetPath string       `json:"relTargetPath,omitempty"`
	FileName      string       `json:"fileName"`
	Extension     string       `json:"extension"`
	Size          int64        `json:"size"`
	ModTime       time.Time    `json:"modTime"`
	Vendor        string       `json:"vendor"`
	Category      string       `json:"category"`
	DateBucket    string       `json:"dateBucket"`
	Reason        string       `json:"reason"`
	Hash          string       `json:"hash,omitempty"`
	KeepPath      string       `json:"keepPath,omitempty"` // for duplicates, path of the file kept
}

// ScanSummary aggregates stats for the dry-run UI cards.
type ScanSummary struct {
	TotalFiles     int   `json:"totalFiles"`
	TotalBytes     int64 `json:"totalBytes"`
	MoveCount      int   `json:"moveCount"`
	MoveBytes      int64 `json:"moveBytes"`
	DuplicateCount int   `json:"duplicateCount"`
	DuplicateBytes int64 `json:"duplicateBytes"`
	DummyCount     int   `json:"dummyCount"`
	DummyBytes     int64 `json:"dummyBytes"`
	SkipCount      int   `json:"skipCount"`
	ReclaimBytes   int64 `json:"reclaimBytes"`
	ScanDurationMs int64 `json:"scanDurationMs"`
	ErrorCount     int   `json:"errorCount"`
}

// ScanResult is returned from the scan API.
type ScanResult struct {
	ScanID   string      `json:"scanId"`
	Config   Config      `json:"config"`
	Summary  ScanSummary `json:"summary"`
	Items    []PlanItem  `json:"items"`
	Warnings []string    `json:"warnings,omitempty"`
}

// ExecuteRequest specifies which plan items to apply.
type ExecuteRequest struct {
	Mode          string     `json:"mode"`          // "move" or "copy"
	DupeAction    string     `json:"dupeAction"`    // "quarantine" or "delete"
	DummyAction   string     `json:"dummyAction"`   // "quarantine" or "delete"
	QuarantineDir string     `json:"quarantineDir"` // quarantine root
	Conflict      string     `json:"conflict"`      // "rename", "skip", "overwrite"
	CleanEmptyDir bool       `json:"cleanEmptyDir"`
	SourceDir     string     `json:"sourceDir"`
	TargetDir     string     `json:"targetDir"`
	UnknownVendor string     `json:"unknownVendor,omitempty"`
	Items         []PlanItem `json:"items"`
}

// ManifestEntry records a single completed file operation for undo.
type ManifestEntry struct {
	Action     string `json:"action"` // "move", "copy", "quarantine", "delete"
	SourcePath string `json:"sourcePath"`
	TargetPath string `json:"targetPath,omitempty"`
	Size       int64  `json:"size"`
	ItemType   string `json:"itemType"`
	Reason     string `json:"reason"`
	Success    bool   `json:"success"`
	Error      string `json:"error,omitempty"`
}

// RunManifest persists execution results for audit and undo.
type RunManifest struct {
	RunID         string          `json:"runId"`
	Timestamp     time.Time       `json:"timestamp"`
	SourceDir     string          `json:"sourceDir"`
	TargetDir     string          `json:"targetDir"`
	QuarantineDir string          `json:"quarantineDir"`
	Mode          string          `json:"mode"`
	SuccessCount  int             `json:"successCount"`
	FailCount     int             `json:"failCount"`
	MovedCount    int             `json:"movedCount"`
	DupeCount     int             `json:"dupeCount"`
	DummyCount    int             `json:"dummyCount"`
	DeletedCount  int             `json:"deletedCount"`
	ReclaimBytes  int64           `json:"reclaimBytes"`
	RemovedDirs   int             `json:"removedDirs"`
	Undone        bool            `json:"undone"`
	Entries       []ManifestEntry `json:"entries"`
}

// UndoResult summarizes restoring a previous run.
type UndoResult struct {
	RunID         string   `json:"runId"`
	RestoredCount int      `json:"restoredCount"`
	RemovedCopies int      `json:"removedCopies"`
	SkippedCount  int      `json:"skippedCount"`
	FailCount     int      `json:"failCount"`
	Errors        []string `json:"errors,omitempty"`
}
