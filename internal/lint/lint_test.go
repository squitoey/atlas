package lint_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/lint"
)

func TestRunChecksTrackedAndNewFilesButNotIgnoredOrTestdataOnes(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, ".gitignore", "build/\n")
	write(t, dir, "tracked.go", "package a\n\n// note\nvar A int\n")
	write(t, dir, "PLAN.md", "# plan\n")
	git(t, dir, "add", ".")
	write(t, dir, "untracked.md", "# new\n")
	write(t, dir, "build/out.md", "# ignored\n")
	write(t, dir, "internal/x/testdata/fixture.md", "# fixture\n")
	write(t, dir, "internal/x/testdata/fixture.go", "// fixture\npackage x\n")
	if got, want := report(t, dir), []string{
		"PLAN.md:1:markdown-allowlist",
		"tracked.go:3:no-comments",
		"untracked.md:1:markdown-allowlist",
	}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestRunAllowsTheRepoGlobsAndTheClaudeSymlink(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, lint.MarkdownAllowlist, "docs/*.md\n\n")
	write(t, dir, "docs/guide.md", "# guide\n")
	write(t, dir, "AGENTS.md", "# agents\n")
	if err := os.Symlink("AGENTS.md", filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if got := report(t, dir); len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestRunRefusesABadAllowlistPatternInsteadOfIgnoringIt(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, lint.MarkdownAllowlist, "docs/[.md\n")
	if _, err := lint.Run(dir); err == nil || !strings.Contains(err.Error(), "bad pattern") {
		t.Fatalf("err %v, want a bad pattern error", err)
	}
}

func report(t *testing.T, dir string) []string {
	t.Helper()
	findings, err := lint.Run(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(findings))
	for _, f := range findings {
		got = append(got, f.Path+":"+strconv.Itoa(f.Line)+":"+f.Rule)
	}
	slices.Sort(got)
	return got
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	return dir
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
