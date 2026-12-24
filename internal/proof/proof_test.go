package proof_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/proof"
)

func TestRunWritesAPassingNoteOnTheTreeThatVerifyAccepts(t *testing.T) {
	dir := repo(t, "true")
	tree, err := proof.Run(dir, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := proof.Verify(dir, "HEAD")
	if err != nil || got != tree {
		t.Fatalf("verify: %q, %v; want %q, nil", got, err, tree)
	}
}

func TestRunHidesTheHooksRepositoryFromTheTestsSoTheirOwnGitCallsCannotReachIt(t *testing.T) {
	dir := repo(t, `test -z "$GIT_DIR$GIT_WORK_TREE$GIT_INDEX_FILE$GIT_PREFIX"`)
	t.Setenv("GIT_DIR", filepath.Join(dir, ".git"))
	t.Setenv("GIT_WORK_TREE", dir)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(dir, ".git", "index"))
	t.Setenv("GIT_PREFIX", "")
	if _, err := proof.Run(dir, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("run: %v; the test command saw the hook's git environment", err)
	}
}

func TestRunWritesNoNoteWhenTheTestsFail(t *testing.T) {
	dir := repo(t, "false")
	if _, err := proof.Run(dir, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, proof.ErrFailed) {
		t.Fatalf("run: %v, want ErrFailed", err)
	}
	if _, err := proof.Verify(dir, "HEAD"); !errors.Is(err, proof.ErrNoProof) {
		t.Fatalf("verify: %v, want ErrNoProof", err)
	}
}

func TestRunRefusesADirtyTreeBecauseTheProofWouldNotMatchTheCommit(t *testing.T) {
	dir := repo(t, "true")
	write(t, dir, "new.txt", "x\n")
	if _, err := proof.Run(dir, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, proof.ErrDirty) {
		t.Fatalf("run: %v, want ErrDirty", err)
	}
}

func TestRunNeedsTheTestCommandFile(t *testing.T) {
	dir := repo(t, "")
	if _, err := proof.Run(dir, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), proof.TestCommand) {
		t.Fatalf("run: %v, want an error naming %s", err, proof.TestCommand)
	}
}

func TestVerifyRejectsANewTreeEvenWhenAnOlderOneHasProof(t *testing.T) {
	dir := repo(t, "true")
	if _, err := proof.Run(dir, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "change.txt", "x\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "change")
	if _, err := proof.Verify(dir, "HEAD"); !errors.Is(err, proof.ErrNoProof) {
		t.Fatalf("verify: %v, want ErrNoProof", err)
	}
}

func TestVerifyRejectsAHandWrittenNoteThatDoesNotSayPass(t *testing.T) {
	dir := repo(t, "true")
	tree := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD^{tree}"))
	git(t, dir, "notes", "--ref="+proof.Ref, "add", "-m", "atlas proof v1\ntree "+tree+"\nresult fail\n", tree)
	if _, err := proof.Verify(dir, "HEAD"); !errors.Is(err, proof.ErrNoProof) {
		t.Fatalf("verify: %v, want ErrNoProof", err)
	}
}

func TestPushMergesNotesFromOtherClonesSoNoProofIsLost(t *testing.T) {
	remote := t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	a := repo(t, "true")
	git(t, a, "remote", "add", "origin", remote)
	git(t, a, "push", "-q", "origin", "HEAD:refs/heads/main")
	b := t.TempDir()
	git(t, b, "clone", "-q", remote, ".")
	identity(t, b)

	if _, err := proof.Run(a, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := proof.Push(a, "origin"); err != nil {
		t.Fatal(err)
	}
	write(t, b, "b.txt", "b\n")
	git(t, b, "add", ".")
	git(t, b, "commit", "-qm", "b")
	git(t, b, "push", "-q", "origin", "HEAD:refs/heads/b")
	if _, err := proof.Run(b, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := proof.Push(b, "origin"); err != nil {
		t.Fatal(err)
	}

	c := t.TempDir()
	git(t, c, "clone", "-q", remote, ".")
	if err := proof.Fetch(c, "origin"); err != nil {
		t.Fatal(err)
	}
	for _, rev := range []string{"origin/main", "origin/b"} {
		if _, err := proof.Verify(c, rev); err != nil {
			t.Fatalf("verify %s in a fresh clone: %v", rev, err)
		}
	}
}

func repo(t *testing.T, command string) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	identity(t, dir)
	write(t, dir, "README", "x\n")
	if command != "" {
		write(t, dir, proof.TestCommand, command+"\n")
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "init")
	return dir
}

func identity(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "test")
	git(t, dir, "config", "commit.gpgsign", "false")
	git(t, dir, "config", "core.hooksPath", "/dev/null")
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
	gitOut(t, dir, args...)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}
