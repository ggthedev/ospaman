package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func touch(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, []byte("# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func targetNames(env Environment) []string {
	var out []string
	for _, f := range DefaultSyncTargets(env) {
		out = append(out, filepath.Base(f.Path))
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ISS-007: bash reads only the first of .bash_profile, .bash_login, .profile.
func TestDefaultSyncTargetsForMacBashDoNotShadowExistingProfile(t *testing.T) {
	home := t.TempDir()
	touch(t, filepath.Join(home, ".profile"))
	names := targetNames(Environment{OS: "darwin", HomeDir: home, ActiveShell: "bash", EUid: 1000})
	if contains(names, ".bash_profile") {
		t.Fatalf("would create .bash_profile and shadow .profile: %v", names)
	}
	if !contains(names, ".profile") {
		t.Fatalf(".profile missing: %v", names)
	}
}

func TestDefaultSyncTargetsPrefersBashLoginOrder(t *testing.T) {
	home := t.TempDir()
	touch(t, filepath.Join(home, ".bash_login"))
	touch(t, filepath.Join(home, ".profile"))
	names := targetNames(Environment{OS: "darwin", HomeDir: home, ActiveShell: "bash", EUid: 1000})
	if contains(names, ".bash_profile") || !contains(names, ".bash_login") {
		t.Fatalf("got %v", names)
	}
}

func TestDefaultSyncTargetsCreatesBashProfileOnlyWhenNoLoginFileExists(t *testing.T) {
	home := t.TempDir()
	names := targetNames(Environment{OS: "darwin", HomeDir: home, ActiveShell: "bash", EUid: 1000})
	if !contains(names, ".bash_profile") {
		t.Fatalf("got %v", names)
	}
}

func startupPaths(env Environment, shell string) []string {
	var out []string
	for _, f := range DiscoverStartupFiles(env, shell) {
		out = append(out, f.Path)
	}
	return out
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// ISS-021: zsh reads the system zshenv before the user's.
func TestZshReadsSystemZshenvFirstOnDarwin(t *testing.T) {
	home := t.TempDir()
	env := Environment{OS: "darwin", HomeDir: home, ActiveShell: "zsh", EUid: 1000, RootPrefix: filepath.Join(home, "root")}
	paths := startupPaths(env, "zsh")
	sys, usr := indexOf(paths, filepath.Join(home, "root/etc/zshenv")), indexOf(paths, filepath.Join(home, ".zshenv"))
	if sys < 0 || usr < 0 || sys > usr {
		t.Fatalf("order wrong: %v", paths)
	}
}

// ISS-021: a bash login shell reads only the first of .bash_profile, .bash_login, .profile.
func TestBashLoginShellListsOnlyTheFileItReads(t *testing.T) {
	cases := []struct {
		name  string
		exist []string
		want  string
		not   []string
	}{
		{"only profile", []string{".profile"}, ".profile", []string{".bash_profile", ".bash_login"}},
		{"profile and bash_profile", []string{".profile", ".bash_profile"}, ".bash_profile", []string{".profile", ".bash_login"}},
		{"login before profile", []string{".profile", ".bash_login"}, ".bash_login", []string{".profile", ".bash_profile"}},
		{"none", nil, ".bash_profile", []string{".profile", ".bash_login"}},
	}
	for _, c := range cases {
		for _, osName := range []string{"darwin", "linux"} {
			home := t.TempDir()
			for _, f := range c.exist {
				touch(t, filepath.Join(home, f))
			}
			env := Environment{OS: osName, HomeDir: home, ActiveShell: "bash", EUid: 1000, RootPrefix: filepath.Join(home, "root")}
			paths := startupPaths(env, "bash")
			if indexOf(paths, filepath.Join(home, c.want)) < 0 {
				t.Errorf("%s/%s: %s missing from %v", c.name, osName, c.want, paths)
			}
			for _, n := range c.not {
				if indexOf(paths, filepath.Join(home, n)) >= 0 {
					t.Errorf("%s/%s: %s should not be listed (%v)", c.name, osName, n, paths)
				}
			}
		}
	}
}
