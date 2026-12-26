package repoconfig_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/repoconfig"
)

func writeConfig(t *testing.T, config, body string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, config), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestEvidenceDirReadsOnePath(t *testing.T) {
	dir, err := repoconfig.EvidenceDir(writeConfig(t, repoconfig.EvidenceConfig, "\n./docs/proofs/\n\n"))
	if err != nil || dir != "docs/proofs" {
		t.Fatalf("got %q, %v", dir, err)
	}
}

func TestEvidenceDirWithoutAConfigIsUnset(t *testing.T) {
	dir, err := repoconfig.EvidenceDir(t.TempDir())
	if err != nil || dir != "" {
		t.Fatalf("got %q, %v", dir, err)
	}
}

func TestEvidenceDirWithAnEmptyConfigIsUnset(t *testing.T) {
	dir, err := repoconfig.EvidenceDir(writeConfig(t, repoconfig.EvidenceConfig, "\n  \n"))
	if err != nil || dir != "" {
		t.Fatalf("got %q, %v", dir, err)
	}
}

func TestEvidenceDirRefusesMoreThanOnePathOrAPathOutsideTheRepository(t *testing.T) {
	for _, body := range []string{"a\nb\n", "/abs\n", "../up\n", ".\n", "..\n"} {
		if _, err := repoconfig.EvidenceDir(writeConfig(t, repoconfig.EvidenceConfig, body)); err == nil {
			t.Errorf("%q: no error", strings.TrimSpace(body))
		}
	}
}

func TestGlossaryFileReadsItsOwnConfig(t *testing.T) {
	root := writeConfig(t, repoconfig.GlossaryConfig, "docs/glossary.md\n")
	file, err := repoconfig.GlossaryFile(root)
	if err != nil || file != "docs/glossary.md" {
		t.Fatalf("got %q, %v", file, err)
	}
	if dir, err := repoconfig.EvidenceDir(root); err != nil || dir != "" {
		t.Fatalf("evidence dir read the glossary config: %q, %v", dir, err)
	}
}

func TestOnePathNamesTheConfigAndWhatItTakes(t *testing.T) {
	_, err := repoconfig.GlossaryFile(writeConfig(t, repoconfig.GlossaryConfig, "a.md\nb.md\n"))
	want := ".atlas/glossary names 2 paths; it takes one glossary file"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}
