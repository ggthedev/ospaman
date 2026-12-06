package audit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ggthedev/ospaman/internal/platform"
)

func writeTestFile(t testing.TB, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func parseOne(t testing.TB, env platform.Environment, path string, kind platform.FileKind) FileReport {
	t.Helper()
	reports := ParseStartupFiles(env, []platform.StartupFile{{Path: path, Shell: "zsh", Kind: kind, Exists: true, Writable: true}})
	if len(reports) == 0 {
		t.Fatal("no report")
	}
	return reports[0]
}

// ISS-018: the helper bodies of a generated path.sh are not user PATH statements.
func TestManagedScriptHelperBodiesAreNotParsedAsOrigins(t *testing.T) {
	home := t.TempDir()
	env := platform.Environment{OS: "darwin", HomeDir: home, ActiveShell: "zsh", EUid: 1000}
	p := platform.ManagedScriptPath(env)
	writeTestFile(t, p, "#!/usr/bin/env sh\n"+
		"_pe_remove() {\n  _pe_new=\"\"\n  PATH=$_pe_new\n}\n\n"+
		"_pe_prepend() {\n  _pe_remove \"$1\"\n  PATH=\"$1${PATH:+:$PATH}\"\n}\n\n"+
		"_pe_remove '/opt/gone'\n"+
		"_pe_prepend \"$HOME\"'/my tools'\n"+
		"_pe_prepend '/opt/it'\\''s'\n\nexport PATH\n")

	fr := parseOne(t, env, p, platform.KindManaged)
	var dirs []string
	for _, o := range fr.Origins {
		dirs = append(dirs, o.ExpandedDir)
		if o.Kind != OriginManagedBlock {
			t.Errorf("unexpected kind %s", o.Kind)
		}
	}
	want := []string{filepath.Join(home, "my tools"), "/opt/it's"}
	if len(dirs) != 2 || dirs[0] != want[0] || dirs[1] != want[1] {
		t.Fatalf("origins = %q, want %q", dirs, want)
	}
}

func TestOldFormatManagedScriptStillParses(t *testing.T) {
	home := t.TempDir()
	env := platform.Environment{OS: "darwin", HomeDir: home, ActiveShell: "zsh", EUid: 1000}
	p := platform.ManagedScriptPath(env)
	writeTestFile(t, p, "_pe_remove \"/opt/gone\"\n_pe_prepend \"$HOME/tools\"\n")
	fr := parseOne(t, env, p, platform.KindManaged)
	if len(fr.Origins) != 1 || fr.Origins[0].ExpandedDir != filepath.Join(home, "tools") {
		t.Fatalf("origins = %+v", fr.Origins)
	}
}
