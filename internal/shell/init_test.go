package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggthedev/ospaman/internal/audit"
)

func TestInitScriptAndWriteApplyFile(t *testing.T) {
	script, err := InitScript("zsh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, "OSPAMAN_APPLY_FILE") {
		t.Fatalf("expected OSPAMAN_APPLY_FILE in init script")
	}
	if _, err := InitScript("unknown"); err == nil {
		t.Fatal("expected error for unsupported shell")
	}

	tmp := filepath.Join(t.TempDir(), "apply.sh")
	t.Setenv("OSPAMAN_APPLY_FILE", tmp)
	err = WriteApplyFile([]audit.PathEntry{
		{ExpandedDir: "/usr/local/bin"},
		{ExpandedDir: ""}, // entries without a directory are skipped
		{ExpandedDir: "/usr/bin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(tmp)
	if string(data) != "export PATH='/usr/local/bin:/usr/bin'\n" {
		t.Fatalf("unexpected apply file: %q", string(data))
	}
}
