package platform

import (
	"reflect"
	"testing"
)

func TestShellQuote(t *testing.T) {
	cases := map[string]string{
		"/opt/x":       `'/opt/x'`,
		"it's":         `'it'\''s'`,
		`a"b`:          `'a"b'`,
		"$(touch x)":   `'$(touch x)'`,
		"with space":   `'with space'`,
		`back\slash`:   `'back\slash'`,
		"":             `''`,
		"/tmp/it's/ok": `'/tmp/it'\''s/ok'`,
	}
	for in, want := range cases {
		if got := ShellQuote(in); got != want {
			t.Errorf("ShellQuote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestShellQuoteDirKeepsLeadingHomeExpandable(t *testing.T) {
	cases := map[string]string{
		"$HOME":             `"$HOME"`,
		"$HOME/my dir":      `"$HOME"'/my dir'`,
		"$HOME/it's":        `"$HOME"'/it'\''s'`,
		"/opt/x":            `'/opt/x'`,
		"/tmp/x$(touch y)":  `'/tmp/x$(touch y)'`,
		"$HOMEX/bin":        `'$HOMEX/bin'`,
		"/tmp/$HOME/inside": `'/tmp/$HOME/inside'`,
	}
	for in, want := range cases {
		if got := ShellQuoteDir(in); got != want {
			t.Errorf("ShellQuoteDir(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestSplitShellWordsRoundTrip(t *testing.T) {
	for _, dir := range []string{"/opt/x", "$HOME", "$HOME/my dir", "$HOME/it's", "/tmp/it's", `/tmp/has"quote`, "/tmp/x$(touch y)", `/tmp/back\slash`} {
		got, ok := SplitShellWords("_pe_prepend " + ShellQuoteDir(dir))
		if !ok || !reflect.DeepEqual(got, []string{"_pe_prepend", dir}) {
			t.Errorf("round trip %q: got %q ok=%v", dir, got, ok)
		}
	}
}

func TestSplitShellWordsLegacyDoubleQuotedForm(t *testing.T) {
	got, ok := SplitShellWords(`_pe_remove "$HOME/old"`)
	if !ok || !reflect.DeepEqual(got, []string{"_pe_remove", "$HOME/old"}) {
		t.Fatalf("got %q ok=%v", got, ok)
	}
}

func TestSplitShellWordsRejectsUnterminated(t *testing.T) {
	if _, ok := SplitShellWords(`_pe_remove "oops`); ok {
		t.Fatal("expected failure for unterminated quote")
	}
}
