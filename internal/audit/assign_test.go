package audit

import (
	"path/filepath"
	"testing"

	"github.com/ggthedev/ospaman/internal/platform"
)

func TestParsePathAssignment(t *testing.T) {
	cases := []struct {
		line                  string
		prefix, value, suffix string
		ok                    bool
	}{
		{`export PATH="/a:$PATH"`, `export PATH="`, `/a:$PATH`, `"`, true},
		{`  export PATH='/a:/b'`, `  export PATH='`, `/a:/b`, `'`, true},
		{`PATH=/a:/b:$PATH`, `PATH=`, `/a:/b:$PATH`, ``, true},
		{`export PATH="/opt/old:$PATH"; export EDITOR=vim`, `export PATH="`, `/opt/old:$PATH`, `"; export EDITOR=vim`, true},
		{`export PATH=/opt/old:$PATH # keep`, `export PATH=`, `/opt/old:$PATH`, ` # keep`, true},
		{`export PATH="$HOME/bin:$PATH"   `, `export PATH="`, `$HOME/bin:$PATH`, `"   `, true},
		// Forms that cannot be rewritten safely.
		{`export PATH="/a":$PATH`, ``, ``, ``, false},
		{`export PATH="$(brew --prefix)/bin:$PATH"`, ``, ``, ``, false},
		{"export PATH=`pwd`:$PATH", ``, ``, ``, false},
		{`export PATH="/a:$PATH`, ``, ``, ``, false},
		{`export FOO=bar`, ``, ``, ``, false},
		{`echo PATH=/a`, ``, ``, ``, false},
	}
	for _, c := range cases {
		a, ok := ParsePathAssignment(c.line)
		if ok != c.ok {
			t.Errorf("%q: ok=%v want %v", c.line, ok, c.ok)
			continue
		}
		if ok && (a.Prefix != c.prefix || a.Value != c.value || a.Suffix != c.suffix) {
			t.Errorf("%q: got (%q,%q,%q) want (%q,%q,%q)", c.line, a.Prefix, a.Value, a.Suffix, c.prefix, c.value, c.suffix)
		}
		if ok && a.With(a.Value) != c.line {
			t.Errorf("%q: With(Value) does not round trip: %q", c.line, a.With(a.Value))
		}
	}
}

// ISS-014: statements that share a line with other commands, and multi-line arrays.
func TestStaticParserHandlesCommonPathForms(t *testing.T) {
	home := t.TempDir()
	env := platform.Environment{OS: "darwin", HomeDir: home, ActiveShell: "zsh", EUid: 1000}
	rc := filepath.Join(home, ".zshrc")
	writeTestFile(t, rc, "export PATH=\"/opt/old:$PATH\"; export EDITOR=vim\n"+
		"PATH=/opt/bare:$PATH # note\n"+
		"path=(\n  /opt/multi\n  /opt/multi2 # inline\n  $path\n)\n"+
		"path=(/opt/oneline $path)\n")
	fr := parseOne(t, env, rc, platform.KindUserRC)

	type row struct {
		dir      string
		line     int
		end      int
		editable bool
		count    int
	}
	var got []row
	for _, o := range fr.Origins {
		got = append(got, row{o.ExpandedDir, o.Line, o.EndLine, o.Editable, o.SegmentCount})
	}
	want := []row{
		{"/opt/old", 1, 1, true, 1},
		{"/opt/bare", 2, 2, true, 1},
		{"/opt/multi", 3, 7, false, 2},
		{"/opt/multi2", 3, 7, false, 2},
		{"/opt/oneline", 8, 8, true, 1},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("origin %d: got %+v want %+v", i, got[i], want[i])
		}
	}
}
