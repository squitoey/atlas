package proof_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/proof"
)

func bugRepo(t *testing.T, test string) (dir, baseTree string) {
	t.Helper()
	dir = repo(t, "sh check.sh")
	write(t, dir, "code.sh", "exit 1\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "bug")
	baseTree = strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD^{tree}"))
	write(t, dir, "code.sh", "exit 0\n")
	write(t, dir, "check.sh", test)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "fix")
	return dir, baseTree
}

func TestRedRecordsWhenTheNewTestFailsOnTheCommitBeforeTheFix(t *testing.T) {
	dir, baseTree := bugRepo(t, "sh code.sh\n")
	tree, err := proof.Red(dir, "HEAD^", []string{"check.sh"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := proof.VerifyRed(dir, "HEAD"); err != nil || got != tree {
		t.Fatalf("verify red: %q, %v; want %q, nil", got, err, tree)
	}
	if !strings.Contains(noteOf(t, dir), "\nred check.sh failed-before "+baseTree+"\n") {
		t.Fatalf("note %q has no red line naming the test and the base tree", noteOf(t, dir))
	}
	if _, err := proof.Verify(dir, "HEAD"); !errors.Is(err, proof.ErrNoProof) {
		t.Fatalf("verify after only a red run: %v, want ErrNoProof because red is not a pass", err)
	}
}

func TestRedRefusesATestThatPassesBeforeTheFixBecauseItDoesNotProveTheBug(t *testing.T) {
	dir, _ := bugRepo(t, "true\n")
	if _, err := proof.Red(dir, "HEAD^", []string{"check.sh"}, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, proof.ErrNotRed) {
		t.Fatalf("red: %v, want ErrNotRed", err)
	}
	if _, err := proof.VerifyRed(dir, "HEAD"); !errors.Is(err, proof.ErrNoRed) {
		t.Fatalf("verify red: %v, want ErrNoRed", err)
	}
}

func TestRedKeepsTheFastPassAlreadyRecordedOnTheTree(t *testing.T) {
	dir, _ := bugRepo(t, "sh code.sh\n")
	if _, err := proof.Run(dir, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := proof.Red(dir, "HEAD^", []string{"check.sh"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := proof.Verify(dir, "HEAD"); err != nil {
		t.Fatalf("verify after red: %v", err)
	}
}

func TestRedRemovesItsTemporaryWorktree(t *testing.T) {
	dir, _ := bugRepo(t, "sh code.sh\n")
	if _, err := proof.Red(dir, "HEAD^", []string{"check.sh"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(gitOut(t, dir, "worktree", "list", "--porcelain"), "worktree "); got != 1 {
		t.Fatalf("%d worktrees after red, want 1", got)
	}
}

func TestRedBaseFlagChoosesTheCommitBeforeTheFix(t *testing.T) {
	dir, baseTree := bugRepo(t, "sh code.sh\n")
	write(t, dir, "later.txt", "x\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "later")
	if _, err := proof.Red(dir, "HEAD^", []string{"check.sh"}, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, proof.ErrNotRed) {
		t.Fatalf("red on HEAD^, which already has the fix: %v, want ErrNotRed", err)
	}
	if _, err := proof.Red(dir, "HEAD~2", []string{"check.sh"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(noteOf(t, dir), "failed-before "+baseTree+"\n") {
		t.Fatalf("note %q does not name the chosen base tree", noteOf(t, dir))
	}
}

func TestRedRefusesADirtyTree(t *testing.T) {
	dir, _ := bugRepo(t, "sh code.sh\n")
	write(t, dir, "new.txt", "x\n")
	if _, err := proof.Red(dir, "HEAD^", []string{"check.sh"}, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, proof.ErrDirty) {
		t.Fatalf("red: %v, want ErrDirty", err)
	}
}

func TestRedRefusesTestPathsThatAreNotCommittedFiles(t *testing.T) {
	dir, _ := bugRepo(t, "sh code.sh\n")
	for _, p := range []string{"missing.sh", "../check.sh", "/check.sh", "./check.sh", "a b.sh", ".atlas"} {
		if _, err := proof.Red(dir, "HEAD^", []string{p}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "test path") {
			t.Fatalf("red %q: %v, want a test path error", p, err)
		}
	}
	if _, err := proof.Red(dir, "HEAD^", nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("red with no test paths passed")
	}
}
