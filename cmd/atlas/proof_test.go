package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/proof"
)

func TestProofThenVerifyPassesAndAFailingTestExitsOne(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
		{"config", "core.hooksPath", "/dev/null"},
	} {
		gitIn(t, dir, args...)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, proof.TestCommand), []byte("true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "init")
	t.Chdir(dir)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"proof", "verify"}, &stdout, &stderr); code != 1 {
		t.Fatalf("verify before proof: exit %d, want 1", code)
	}
	if code := run([]string{"proof"}, &stdout, &stderr); code != 0 {
		t.Fatalf("proof: exit %d, want 0; stderr %q", code, stderr.String())
	}
	stdout.Reset()
	if code := run([]string{"proof", "verify", "HEAD"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "has a passing proof") {
		t.Fatalf("verify: exit %d, stdout %q", code, stdout.String())
	}

	if err := os.WriteFile(proof.TestCommand, []byte("false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "commit", "-qam", "break")
	if code := run([]string{"proof"}, &stdout, &stderr); code != 1 {
		t.Fatalf("proof with failing tests: exit %d, want 1", code)
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
