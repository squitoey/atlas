package proof_test

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/proof"
)

const zeroSHA = "0000000000000000000000000000000000000000"

func branch(t *testing.T, dir, name, file string) string {
	t.Helper()
	git(t, dir, "switch", "-q", "-c", name, "main")
	write(t, dir, file, name+"\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", name)
	git(t, dir, "switch", "-q", "main")
	return strings.TrimSpace(gitOut(t, dir, "rev-parse", name))
}

func treeOf(t *testing.T, dir, rev string) string {
	t.Helper()
	return strings.TrimSpace(gitOut(t, dir, "rev-parse", rev+"^{tree}"))
}

func pushLine(ref, sha string) string {
	return ref + " " + sha + " " + ref + " " + zeroSHA + "\n"
}

func TestPrePushProvesTheTreeOfEveryPushedRefAndNotTheCheckedOutTree(t *testing.T) {
	dir := repo(t, "test ! -e broken")
	a := branch(t, dir, "a", "a.txt")
	b := branch(t, dir, "b", "b.txt")
	write(t, dir, "broken", "x\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "checked out, and failing")
	stdin := strings.NewReader(pushLine("refs/heads/a", a) + pushLine("refs/heads/b", b))
	outcomes, err := proof.PrePush(dir, proof.Fast, stdin, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 2 {
		t.Fatalf("%d outcomes, want one per pushed tree: %+v", len(outcomes), outcomes)
	}
	for _, rev := range []string{"a", "b"} {
		if _, err := proof.Verify(dir, rev); err != nil {
			t.Fatalf("verify pushed ref %s: %v", rev, err)
		}
	}
	if _, err := proof.Verify(dir, "HEAD"); !errors.Is(err, proof.ErrNoProof) {
		t.Fatalf("verify the checked-out tree, which was not pushed: %v, want ErrNoProof", err)
	}
	if got := strings.Count(gitOut(t, dir, "worktree", "list", "--porcelain"), "worktree "); got != 1 {
		t.Fatalf("%d worktrees after the pre-push proof, want 1", got)
	}
	if status := gitOut(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("the pre-push proof changed the working tree:\n%s", status)
	}
}

func TestPrePushProvesATreeOnceWhenTwoRefsShareIt(t *testing.T) {
	dir := repo(t, "true")
	a := branch(t, dir, "a", "a.txt")
	git(t, dir, "tag", "-a", "-m", "release", "v1", a)
	tag := strings.TrimSpace(gitOut(t, dir, "rev-parse", "v1"))
	var stdout bytes.Buffer
	stdin := strings.NewReader(pushLine("refs/heads/a", a) + pushLine("refs/tags/v1", tag) + pushLine("refs/heads/other", a))
	outcomes, err := proof.PrePush(dir, proof.Fast, stdin, &stdout, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 1 || outcomes[0].Tree != treeOf(t, dir, a) || outcomes[0].Skipped {
		t.Fatalf("outcomes %+v, want one run on tree %s", outcomes, treeOf(t, dir, a))
	}
}

func TestPrePushSkipsDeletionsAndRefsThatAreNotCommits(t *testing.T) {
	dir := repo(t, "false")
	blob := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD:README"))
	git(t, dir, "tag", "-a", "-m", "a blob", "blob-tag", blob)
	tag := strings.TrimSpace(gitOut(t, dir, "rev-parse", "blob-tag"))
	stdin := strings.NewReader(pushLine("(delete)", zeroSHA) + pushLine("refs/tags/blob-tag", tag) + pushLine("refs/tags/raw-blob", blob) + "\n")
	outcomes, err := proof.PrePush(dir, proof.Fast, stdin, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil || len(outcomes) != 0 {
		t.Fatalf("pre-push: %+v, %v; want nothing proven and no error", outcomes, err)
	}
}

func TestPrePushWithNoRefsProvesNothingAndSucceeds(t *testing.T) {
	dir := repo(t, "false")
	outcomes, err := proof.PrePush(dir, proof.Fast, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil || len(outcomes) != 0 {
		t.Fatalf("pre-push: %+v, %v; want nothing proven and no error", outcomes, err)
	}
}

func TestPrePushRefusesALineThatIsNotFourFields(t *testing.T) {
	dir := repo(t, "true")
	if _, err := proof.PrePush(dir, proof.Fast, strings.NewReader("refs/heads/main HEAD\n"), &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "four fields") {
		t.Fatalf("pre-push: %v, want an error naming the four fields", err)
	}
}

func TestPrePushFailsWhenAPushedTreeFailsItsTestsAndRecordsNoPassForIt(t *testing.T) {
	dir := repo(t, "test ! -e broken")
	write(t, dir, "broken", "x\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "broken")
	broken := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "switch", "-q", "--detach", "HEAD^")
	if _, err := proof.PrePush(dir, proof.Fast, strings.NewReader(pushLine("refs/heads/main", broken)), &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, proof.ErrFailed) {
		t.Fatalf("pre-push: %v, want ErrFailed", err)
	}
	if _, err := proof.Verify(dir, broken); !errors.Is(err, proof.ErrNoProof) {
		t.Fatalf("verify: %v, want ErrNoProof", err)
	}
	if got := strings.Count(gitOut(t, dir, "worktree", "list", "--porcelain"), "worktree "); got != 1 {
		t.Fatalf("%d worktrees after a failed run, want 1", got)
	}
}

func TestProveRevRunsInPlaceWhenTheRevisionIsTheCleanCheckedOutTree(t *testing.T) {
	dir := repo(t, `test "$(basename "$PWD")" = "$(cat name)"`)
	write(t, dir, "name", "\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "name")
	name := filepath.Base(dir)
	write(t, dir, "name", name+"\n")
	git(t, dir, "commit", "-qam", "name the checkout")
	if _, err := proof.ProveRev(dir, "HEAD", proof.Fast, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("prove HEAD in place: %v", err)
	}
	write(t, dir, "dirty.txt", "x\n")
	if _, err := proof.ProveRev(dir, "HEAD", proof.Full, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, proof.ErrFailed) {
		t.Fatalf("prove HEAD with a dirty checkout: %v, want ErrFailed because it ran in a temporary worktree", err)
	}
}

func TestProveRevSkipsATreeThatAlreadyPassedAtThatLevelOrHigher(t *testing.T) {
	dir := repo(t, "true")
	if _, err := proof.RunLevel(dir, proof.Full, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	outcome, err := proof.ProveRev(dir, "HEAD", proof.Fast, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil || !outcome.Skipped {
		t.Fatalf("prove fast after a full pass: %+v, %v; want skipped", outcome, err)
	}
	outcome, err = proof.ProveRev(dir, "HEAD", proof.Deep, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil || outcome.Skipped {
		t.Fatalf("prove deep after a full pass: %+v, %v; want a run", outcome, err)
	}
}
