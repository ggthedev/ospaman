// Package audit implements hybrid static and dynamic $PATH origin discovery,
// runtime-vs-persisted classification, directory health checks, and binary
// shadowing diagnostics.
package audit

import "github.com/ggthedev/ospaman/internal/platform"

// OriginKind identifies how a $PATH mutation was introduced.
type OriginKind string

const (
	OriginStaticAssign OriginKind = "static_assign"
	OriginZshArray     OriginKind = "zsh_array"
	OriginEtcPaths     OriginKind = "etc_paths"
	OriginEtcEnv       OriginKind = "etc_env"
	OriginDynamicEval  OriginKind = "dynamic_eval"
	OriginManagedBlock OriginKind = "managed_block"
	OriginShellTrace   OriginKind = "shell_trace"
	OriginRuntime      OriginKind = "runtime"
)

// PathOp describes how an origin mutates $PATH.
type PathOp string

const (
	OpPrepend PathOp = "prepend"
	OpAppend  PathOp = "append"
	OpReplace PathOp = "replace"
	OpRemove  PathOp = "remove"
)

// EntryStatus summarizes the health of a directory in $PATH.
type EntryStatus string

const (
	StatusOK          EntryStatus = "OK"
	StatusMissing     EntryStatus = "MISSING"
	StatusNotDir      EntryStatus = "NOT_DIR"
	StatusNoPerm      EntryStatus = "NO_PERM"
	StatusDuplicate   EntryStatus = "DUP"
	StatusRuntimeOnly EntryStatus = "RUNTIME"
)

// TraceStatus indicates whether the shell trace succeeded.
type TraceStatus string

const (
	TraceOK       TraceStatus = "ok"
	TraceTimedOut TraceStatus = "timed_out"
	TraceSkipped  TraceStatus = "skipped"
	TraceFailed   TraceStatus = "failed"
)

// Origin records a single file/line where a $PATH directory is added or modified.
type Origin struct {
	File         string     `json:"file"`
	Line         int        `json:"line"`
	EndLine      int        `json:"end_line"`
	Kind         OriginKind `json:"kind"`
	Op           PathOp     `json:"op"`
	RawStatement string     `json:"raw_statement"`
	RawSegment   string     `json:"raw_segment"`
	ExpandedDir  string     `json:"expanded_dir"`
	Editable     bool       `json:"editable"`
	RootOnly     bool       `json:"root_only"`
	SegmentCount int        `json:"segment_count"`
	Note         string     `json:"note,omitempty"`
}

// PathEntry represents one positional entry in the effective $PATH.
type PathEntry struct {
	Index         int         `json:"index"`
	RawDir        string      `json:"raw_dir"`
	ExpandedDir   string      `json:"expanded_dir"`
	Origins       []Origin    `json:"origins"`
	Status        EntryStatus `json:"status"`
	IsDuplicate   bool        `json:"is_duplicate"`
	IsRuntimeOnly bool        `json:"is_runtime_only"`
	SymlinkTarget string      `json:"symlink_target,omitempty"`
	ExecCount     int         `json:"exec_count"`
}

// FileReport summarizes all PATH-related statements found in one startup or sourced file.
type FileReport struct {
	File      platform.StartupFile `json:"file"`
	SourcedBy string               `json:"sourced_by,omitempty"`
	Origins   []Origin             `json:"origins"`
	Warnings  []string             `json:"warnings,omitempty"`
}

// ShadowCollision records a command name present in multiple $PATH directories.
type ShadowCollision struct {
	CommandName  string   `json:"command_name"`
	WinnerDir    string   `json:"winner_dir"`
	ShadowedDirs []string `json:"shadowed_dirs"`
}

// ShellDrift captures differences between zsh and bash configured $PATHs.
type ShellDrift struct {
	OnlyInZsh  []string `json:"only_in_zsh,omitempty"`
	OnlyInBash []string `json:"only_in_bash,omitempty"`
}

// AuditReport is the complete result of auditing $PATH and shell startup files.
type AuditReport struct {
	OS          string            `json:"os"`
	ActiveShell string            `json:"active_shell"`
	TraceStatus TraceStatus       `json:"trace_status"`
	Entries     []PathEntry       `json:"entries"`
	Files       []FileReport      `json:"files"`
	Collisions  []ShadowCollision `json:"collisions"`
	Drift       ShellDrift        `json:"drift"`
	Warnings    []string          `json:"warnings,omitempty"`
}
