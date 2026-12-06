# Go Package Reference

## github.com/ggthedev/ospaman/internal/audit

```go
package audit // import "github.com/ggthedev/ospaman/internal/audit"

Package audit implements hybrid static and dynamic $PATH origin discovery,
runtime-vs-persisted classification, directory health checks, and binary
shadowing diagnostics.

type AuditReport struct{ ... }
    func RunAudit(ctx context.Context, opts Options) AuditReport
type EntryStatus string
    const StatusOK EntryStatus = "OK" ...
type FileReport struct{ ... }
    func ParseStartupFiles(env platform.Environment, files []platform.StartupFile) []FileReport
type Options struct{ ... }
type Origin struct{ ... }
type OriginKind string
    const OriginStaticAssign OriginKind = "static_assign" ...
type PathAssignment struct{ ... }
    func ParsePathAssignment(line string) (PathAssignment, bool)
type PathEntry struct{ ... }
type PathOp string
    const OpPrepend PathOp = "prepend" ...
type ShadowCollision struct{ ... }
type ShellDrift struct{ ... }
type TraceResult struct{ ... }
    func RunShellTrace(ctx context.Context, env platform.Environment, shell string) TraceResult
type TraceStatus string
    const TraceOK TraceStatus = "ok" ...
```

## github.com/ggthedev/ospaman/internal/platform

```go
package platform // import "github.com/ggthedev/ospaman/internal/platform"

Package platform provides OS-specific shell startup file discovery, permission
inspection, and symlink-preserving $HOME path normalization for macOS (darwin)
and Linux.

var BashLoginFiles = []string{ ... }
func BackupRootDir(env Environment) string
func ExpandHome(p, homeDir string) string
func IsManagedScript(env Environment, p string) bool
func LegacyBackupRootDir(env Environment) string
func LegacyManagedScriptPath(env Environment) string
func ManagedScriptPath(env Environment) string
func ShellQuote(s string) string
func ShellQuoteDir(p string) string
func SplitShellWords(line string) (words []string, ok bool)
func ToPortableHome(p, homeDir string) string
type Environment struct{ ... }
    func CurrentEnv() Environment
type FileKind string
    const KindEtcPaths FileKind = "etc_paths" ...
type StartupFile struct{ ... }
    func DefaultSyncTargets(env Environment) []StartupFile
    func DiscoverStartupFiles(env Environment, shell string) []StartupFile
```

## github.com/ggthedev/ospaman/internal/shell

```go
package shell // import "github.com/ggthedev/ospaman/internal/shell"

Package shell emits POSIX shell wrapper functions enabling live parent-shell
$PATH updates upon exiting ospaman.

func ExportCommand(path string) string
func InitScript(sh string) (string, error)
func WriteApplyFile(entries []audit.PathEntry) error
```

## github.com/ggthedev/ospaman/internal/sync

```go
package sync // import "github.com/ggthedev/ospaman/internal/sync"

Package sync plans and applies synchronized $PATH edits across
user shell configuration files and the managed precedence layer
(~/.config/ospaman/path.sh), with unified diffs, atomic writes, and timestamped
backups.

var ErrChangedSincePlan = errors.New("file changed since the plan was made")
var ErrRootFile = errors.New(...)
func ComputeUnifiedDiff(path, before, after string) string
func RestoreBackup(env platform.Environment, backupID string) (snapshotID string, err error)
type BackupFileEntry struct{ ... }
type BackupRecord struct{ ... }
    func ApplyPlan(env platform.Environment, plan *ChangePlan) (*BackupRecord, error)
    func ListBackups(env platform.Environment) ([]BackupRecord, error)
type ChangePlan struct{ ... }
    func PlanDirectOrder(opts SyncOptions, desired []audit.PathEntry, report audit.AuditReport) (*ChangePlan, error)
    func PlanFileLineEdit(opts SyncOptions, filePath string, lineNo int, action LineAction, ...) (*ChangePlan, error)
type FileEdit struct{ ... }
type LineAction string
    const ActionCommentToggle LineAction = "comment_toggle" ...
type SyncOptions struct{ ... }
```

## github.com/ggthedev/ospaman/internal/tui

```go
package tui // import "github.com/ggthedev/ospaman/internal/tui"

Package tui implements the interactive Charmbracelet Bubble Tea terminal UI for
auditing, reordering, editing, and syncing $PATH across shell configs.

type Model struct{ ... }
    func NewModel(env platform.Environment, report audit.AuditReport) Model
type SyncTargetToggle struct{ ... }
```

## github.com/ggthedev/ospaman/internal/version

```go
package version // import "github.com/ggthedev/ospaman/internal/version"

Package version provides build-time SemVer, commit, and platform metadata
injected via Go -ldflags during build.

var Version = "0.1.0-dev" ...
func Info() string
```

