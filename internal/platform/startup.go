// Package platform provides OS-specific shell startup file discovery,
// permission inspection, and symlink-preserving $HOME path normalization
// for macOS (darwin) and Linux.
package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// FileKind classifies the format and role of a shell startup or config file.
type FileKind string

const (
	KindEtcPaths  FileKind = "etc_paths"
	KindEtcPathsD FileKind = "etc_paths_d"
	KindEtcEnv    FileKind = "etc_env"
	KindEtcRC     FileKind = "etc_rc"
	KindUserRC    FileKind = "user_rc"
	KindManaged   FileKind = "managed"
)

// StartupFile describes a single shell startup or environment configuration file.
type StartupFile struct {
	Path     string   `json:"path"`
	Shell    string   `json:"shell"`
	Order    int      `json:"order"`
	Kind     FileKind `json:"kind"`
	IsSystem bool     `json:"is_system"`
	RootOnly bool     `json:"root_only"`
	Exists   bool     `json:"exists"`
	Writable bool     `json:"writable"`
}

// Environment encapsulates OS, user home, and optional root prefix for testing.
type Environment struct {
	OS          string
	HomeDir     string
	ActiveShell string
	RootPrefix  string // Optional root prefix (e.g. temp dir in tests).
	EUid        int
}

// CurrentEnv returns the live runtime Environment.
func CurrentEnv() Environment {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}
	sh := filepath.Base(os.Getenv("SHELL"))
	if sh == "" || sh == "." {
		if runtime.GOOS == "darwin" {
			sh = "zsh"
		} else {
			sh = "bash"
		}
	}
	return Environment{
		OS:          runtime.GOOS,
		HomeDir:     home,
		ActiveShell: sh,
		EUid:        os.Geteuid(),
	}
}

// ManagedScriptPath returns the canonical managed PATH script location (~/.config/ospaman/path.sh).
func ManagedScriptPath(env Environment) string {
	return filepath.Join(env.HomeDir, ".config", "ospaman", "path.sh")
}

// LegacyManagedScriptPath is where builds from before the rename kept the managed script
// (~/.config/patheditor/path.sh). It is still read so an upgrade loses nothing.
func LegacyManagedScriptPath(env Environment) string {
	return filepath.Join(env.HomeDir, ".config", "patheditor", "path.sh")
}

// LegacyBackupRootDir is where builds from before the rename stored backups.
func LegacyBackupRootDir(env Environment) string {
	return filepath.Join(env.HomeDir, ".local", "state", "patheditor", "backups")
}

// IsManagedScript reports whether p is the current or the legacy managed script.
func IsManagedScript(env Environment, p string) bool {
	return p == ManagedScriptPath(env) || p == LegacyManagedScriptPath(env)
}

// BackupRootDir returns the directory used to store timestamped file backups.
func BackupRootDir(env Environment) string {
	return filepath.Join(env.HomeDir, ".local", "state", "ospaman", "backups")
}

// startupSpec describes one startup file, or a glob of them, before it is resolved on disk.
type startupSpec struct {
	path   string
	kind   FileKind
	system bool
	glob   bool
}

// DiscoverStartupFiles returns all relevant startup files for the given OS and shell
// in the order the shell reads them.
func DiscoverStartupFiles(env Environment, shell string) []StartupFile {
	sysPath := func(p string) string {
		if env.RootPrefix != "" {
			return filepath.Join(env.RootPrefix, strings.TrimPrefix(p, "/"))
		}
		return p
	}
	etc := func(p string, kind FileKind) startupSpec { return startupSpec{sysPath(p), kind, true, false} }
	etcGlob := func(p string, kind FileKind) startupSpec { return startupSpec{sysPath(p), kind, true, true} }
	user := func(name string) startupSpec {
		return startupSpec{filepath.Join(env.HomeDir, name), KindUserRC, false, false}
	}
	// A bash login shell reads only the first of these that exists. When none
	// does, .bash_profile is the one a new file would be created as.
	bashLogin := func() startupSpec {
		for _, name := range BashLoginFiles {
			if info, err := os.Stat(filepath.Join(env.HomeDir, name)); err == nil && !info.IsDir() {
				return user(name)
			}
		}
		return user(BashLoginFiles[0])
	}

	var specs []startupSpec
	zsh := shell == "zsh"
	switch {
	case env.OS == "darwin" && zsh:
		// zsh reads the system zshenv before the user's; /etc/zprofile runs path_helper,
		// which in turn reads /etc/paths and /etc/paths.d.
		specs = []startupSpec{
			etc("/etc/zshenv", KindEtcRC), user(".zshenv"),
			etc("/etc/zprofile", KindEtcRC), etc("/etc/paths", KindEtcPaths), etcGlob("/etc/paths.d/*", KindEtcPathsD),
			user(".zprofile"), etc("/etc/zshrc", KindEtcRC), user(".zshrc"), user(".zlogin"),
		}
	case env.OS == "darwin":
		specs = []startupSpec{
			etc("/etc/profile", KindEtcRC), etc("/etc/paths", KindEtcPaths), etcGlob("/etc/paths.d/*", KindEtcPathsD),
			bashLogin(), etc("/etc/bashrc", KindEtcRC), user(".bashrc"),
		}
	case zsh:
		specs = []startupSpec{
			etc("/etc/environment", KindEtcEnv), etc("/etc/zsh/zshenv", KindEtcRC), user(".zshenv"),
			etc("/etc/zsh/zprofile", KindEtcRC), user(".zprofile"), etc("/etc/zsh/zshrc", KindEtcRC),
			user(".zshrc"), user(".zlogin"),
		}
	default: // linux bash / sh
		specs = []startupSpec{
			etc("/etc/environment", KindEtcEnv), etc("/etc/profile", KindEtcRC), etcGlob("/etc/profile.d/*.sh", KindEtcRC),
			bashLogin(), etc("/etc/bash.bashrc", KindEtcRC), user(".bashrc"),
		}
	}

	var result []StartupFile
	order := 1
	for _, spec := range specs {
		if spec.glob {
			matches, err := filepath.Glob(spec.path)
			if err != nil {
				continue
			}
			sort.Strings(matches)
			for _, m := range matches {
				info, err := os.Stat(m)
				if err != nil || info.IsDir() {
					continue
				}
				result = append(result, buildStartupFile(env, m, shell, order, spec.kind, spec.system))
				order++
			}
			continue
		}
		result = append(result, buildStartupFile(env, spec.path, shell, order, spec.kind, spec.system))
		order++
	}
	return result
}

func buildStartupFile(env Environment, path, shell string, order int, kind FileKind, isSystem bool) StartupFile {
	info, err := os.Stat(path)
	exists := err == nil && !info.IsDir()
	rootOnly := isSystem && env.EUid != 0
	writable := !rootOnly && isWritable(path, exists)
	return StartupFile{
		Path:     path,
		Shell:    shell,
		Order:    order,
		Kind:     kind,
		IsSystem: isSystem,
		RootOnly: rootOnly,
		Exists:   exists,
		Writable: writable,
	}
}

func isWritable(path string, exists bool) bool {
	if exists {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			return false
		}
		_ = f.Close()
		return true
	}
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	return true
}

// DefaultSyncTargets auto-detects existing user rc files plus the active $SHELL rc file.
// Unused shell rc files that do not exist are excluded unless explicitly enabled by the user.
func DefaultSyncTargets(env Environment) []StartupFile {
	candidates := []struct {
		name  string
		shell string
	}{
		{".zshrc", "zsh"},
		{".zprofile", "zsh"},
		{".bashrc", "bash"},
		{".bash_profile", "bash"},
		{".bash_login", "bash"},
		{".profile", "sh"},
	}

	exists := func(name string) bool {
		info, err := os.Stat(filepath.Join(env.HomeDir, name))
		return err == nil && !info.IsDir()
	}

	activePrimary := ".zshrc"
	if env.ActiveShell == "bash" {
		if env.OS == "darwin" {
			// bash reads only the first of these. Creating .bash_profile while
			// another one exists would silently stop that file from loading.
			activePrimary = ".bash_profile"
			for _, name := range BashLoginFiles {
				if exists(name) {
					activePrimary = name
					break
				}
			}
		} else {
			activePrimary = ".bashrc"
		}
	}

	var targets []StartupFile
	order := 1
	for _, c := range candidates {
		if exists(c.name) || c.name == activePrimary {
			targets = append(targets, buildStartupFile(env, filepath.Join(env.HomeDir, c.name), c.shell, order, KindUserRC, false))
			order++
		}
	}
	return targets
}

// BashLoginFiles lists the files a bash login shell looks for, in order; only
// the first one that exists is read.
var BashLoginFiles = []string{".bash_profile", ".bash_login", ".profile"}

// ToPortableHome normalizes a home-relative path into "$HOME/..." without collapsing symlinks.
func ToPortableHome(p, homeDir string) string {
	if p == "" || homeDir == "" {
		return p
	}
	cleaned := filepath.Clean(p)
	cleanHome := filepath.Clean(homeDir)
	if cleaned == cleanHome {
		return "$HOME"
	}
	prefix := cleanHome + string(filepath.Separator)
	if strings.HasPrefix(cleaned, prefix) {
		rel := strings.TrimPrefix(cleaned, prefix)
		return "$HOME/" + filepath.ToSlash(rel)
	}
	if p == "~" {
		return "$HOME"
	}
	if strings.HasPrefix(p, "~/") {
		return "$HOME/" + strings.TrimPrefix(p, "~/")
	}
	return p
}

// ExpandHome expands leading "~", "$HOME", or "${HOME}" using homeDir without resolving symlinks.
func ExpandHome(p, homeDir string) string {
	if p == "" || homeDir == "" {
		return p
	}
	if p == "~" || p == "$HOME" || p == "${HOME}" {
		return homeDir
	}
	for _, prefix := range []string{"~/", "$HOME/", "${HOME}/"} {
		if strings.HasPrefix(p, prefix) {
			return filepath.Join(homeDir, strings.TrimPrefix(p, prefix))
		}
	}
	return p
}
