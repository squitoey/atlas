package proof_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/proof"
)

func TestPushUnionsLevelsThatTwoClonesRecordedOnTheSameTree(t *testing.T) {
	remote := t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	a := repo(t, "true")
	git(t, a, "remote", "add", "origin", remote)
	git(t, a, "push", "-q", "origin", "HEAD:refs/heads/main")
	b := t.TempDir()
	git(t, b, "clone", "-q", remote, ".")
	identity(t, b)

	if _, err := proof.RunLevel(a, proof.Fast, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := proof.RunLevel(b, proof.Full, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := proof.RunLevel(b, proof.Deep, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := proof.Push(a, "origin"); err != nil {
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
	if _, err := proof.VerifyLevel(c, "origin/main", proof.Deep); err != nil {
		t.Fatalf("verify deep in a fresh clone: %v", err)
	}
	note := noteOf(t, c)
	for _, level := range []string{"fast", "full", "deep"} {
		if !strings.Contains(note, "\npass "+level+" true") {
			t.Fatalf("merged note %q lost the %s pass", note, level)
		}
	}
}

func TestPushUnionsAVersionOneNoteWithAVersionTwoNoteOnTheSameTree(t *testing.T) {
	remote := t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	a := repo(t, "true")
	git(t, a, "remote", "add", "origin", remote)
	git(t, a, "push", "-q", "origin", "HEAD:refs/heads/main")
	tree := strings.TrimSpace(gitOut(t, a, "rev-parse", "HEAD^{tree}"))
	git(t, a, "notes", "--ref="+proof.Ref, "add", "-m", "atlas proof v1\ntree "+tree+"\nresult pass\ncommand true\n", tree)
	if err := proof.Push(a, "origin"); err != nil {
		t.Fatal(err)
	}
	b := t.TempDir()
	git(t, b, "clone", "-q", remote, ".")
	identity(t, b)
	if _, err := proof.RunLevel(b, proof.Full, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := proof.Push(b, "origin"); err != nil {
		t.Fatal(err)
	}
	if err := proof.Fetch(a, "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := proof.VerifyLevel(a, "HEAD", proof.Full); err != nil {
		t.Fatalf("verify full after merging a v1 and a v2 note: %v", err)
	}
	if note := noteOf(t, a); !strings.Contains(note, "atlas proof v1\n") || !strings.Contains(note, "pass full true") {
		t.Fatalf("note %q is not the union of the v1 and v2 notes", note)
	}
}

func handNote(t *testing.T, body string) string {
	t.Helper()
	dir := repo(t, "true")
	tree := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD^{tree}"))
	git(t, dir, "notes", "--ref="+proof.Ref, "add", "-m", strings.ReplaceAll(body, "TREE", tree), tree)
	return dir
}

func TestVerifyAcceptsNoteLinesInAnyOrderAsASortedMergeLeavesThem(t *testing.T) {
	dir := handNote(t, "red check.sh failed-before abc\ntree TREE\npass full go test\natlas proof v2\npass fast go test\n")
	if _, err := proof.VerifyLevel(dir, "HEAD", proof.Full); err != nil {
		t.Fatalf("verify full: %v", err)
	}
	if _, err := proof.VerifyRed(dir, "HEAD"); err != nil {
		t.Fatalf("verify red: %v", err)
	}
}

func TestVerifyRejectsNotesWhoseTreeLinesDoNotNameExactlyThisTree(t *testing.T) {
	for name, body := range map[string]string{
		"other tree":     "atlas proof v2\ntree 0000000000000000000000000000000000000000\npass fast true\n",
		"two trees":      "atlas proof v2\ntree TREE\ntree 0000000000000000000000000000000000000000\npass fast true\n",
		"no tree":        "atlas proof v2\npass fast true\n",
		"no header":      "tree TREE\npass fast true\n",
		"v1 pass + fail": "atlas proof v1\ntree TREE\nresult pass\nresult fail\ncommand true\n",
		"v2 with result": "atlas proof v2\ntree TREE\nresult pass\n",
		"unknown line":   "atlas proof v2\ntree TREE\npass fast true\nsomething else\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := handNote(t, body)
			if _, err := proof.Verify(dir, "HEAD"); !errors.Is(err, proof.ErrNoProof) {
				t.Fatalf("verify: %v, want ErrNoProof", err)
			}
		})
	}
}
