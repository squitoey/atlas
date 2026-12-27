package checkout

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
		{"config", "commit.gpgsign", "false"},
		{"config", "core.hooksPath", "/dev/null"},
		{"commit", "-q", "--allow-empty", "-m", "init"},
	} {
		run(t, dir, args...)
	}
	return dir
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = withoutRepositoryEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestDetachedChecksOutTheCommitAndRemoveLeavesNoWorktreeOrDirectory(t *testing.T) {
	dir := repo(t)
	tree, err := Detached(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, tree.Dir(), "rev-parse", "HEAD")); got != strings.TrimSpace(run(t, dir, "rev-parse", "HEAD")) {
		t.Fatalf("checkout at %s, want HEAD", got)
	}
	if err := tree.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(tree.Dir())); !os.IsNotExist(err) {
		t.Fatalf("temporary directory left behind: %v", err)
	}
	if got := strings.Count(run(t, dir, "worktree", "list", "--porcelain"), "worktree "); got != 1 {
		t.Fatalf("%d worktrees after Remove, want 1", got)
	}
}

func TestDetachedRemovesItsTemporaryDirectoryWhenTheRevisionDoesNotExist(t *testing.T) {
	dir := repo(t)
	before, _ := filepath.Glob(filepath.Join(os.TempDir(), tempPrefix+"*"))
	if _, err := Detached(dir, "no-such-revision"); err == nil {
		t.Fatal("checkout of a missing revision passed")
	}
	after, _ := filepath.Glob(filepath.Join(os.TempDir(), tempPrefix+"*"))
	if len(after) > len(before) {
		t.Fatalf("temporary directories grew from %d to %d", len(before), len(after))
	}
}

func TestRemoveTempRefusesADirectoryItDidNotCreate(t *testing.T) {
	other := t.TempDir()
	if err := removeTemp(other); err == nil || !strings.Contains(err.Error(), "not an atlas temporary checkout") {
		t.Fatalf("removeTemp(%q): %v, want a refusal", other, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("the refused directory is gone: %v", err)
	}
}
