package gitscan_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/gitscan"
)

func TestStagedIncludesEachStagedFileAndItsPath(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "docs/acme.txt", "line one\nline two\n")
	run(t, dir, "add", ".")
	texts, err := gitscan.Staged(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []gitscan.Text{
		{Where: "path docs/acme.txt", Line: 1, Body: "docs/acme.txt"},
		{Where: "docs/acme.txt", Line: 1, Body: "line one\nline two\n"},
	}
	if !slices.Equal(texts, want) {
		t.Fatalf("got %v, want %v", texts, want)
	}
}

func TestStagedSkipsDeletedFilesBecauseTheyLeaveNothingBehind(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "gone.txt", "x\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "add")
	run(t, dir, "rm", "-q", "gone.txt")
	texts, err := gitscan.Staged(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(texts) != 0 {
		t.Fatalf("got %v, want nothing", texts)
	}
}

func TestHistoryCoversMessagesPathsAndAddedLinesOnEveryBranch(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "a.txt", "first\nsecond\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "subject one\n\nbody one")
	run(t, dir, "checkout", "-qb", "side")
	write(t, dir, "a.txt", "first\nchanged\n")
	run(t, dir, "commit", "-qam", "subject two")
	texts, err := gitscan.History(dir)
	if err != nil {
		t.Fatal(err)
	}
	bodies := make([]string, 0, len(texts))
	for _, text := range texts {
		bodies = append(bodies, strings.TrimSpace(text.Body))
	}
	for _, want := range []string{"subject one\n\nbody one", "subject two", "a.txt", "first", "second", "changed"} {
		if !slices.Contains(bodies, want) {
			t.Errorf("history is missing %q in %q", want, bodies)
		}
	}
	for _, text := range texts {
		if text.Body == "changed" && text.Line != 2 {
			t.Errorf("changed line reported at %d, want 2", text.Line)
		}
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	run(t, dir, "config", "user.email", "test@example.com")
	run(t, dir, "config", "user.name", "test")
	run(t, dir, "config", "commit.gpgsign", "false")
	run(t, dir, "config", "core.hooksPath", "/dev/null")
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

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
