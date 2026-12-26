package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/proof"
)

func proofRepo(t *testing.T, testCommand string) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
		{"config", "commit.gpgsign", "false"},
		{"config", "core.hooksPath", "/dev/null"},
	} {
		gitIn(t, dir, args...)
	}
	writeIn(t, dir, proof.TestCommand, testCommand)
	writeIn(t, dir, "code.sh", "exit 1\n")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "bug")
	t.Chdir(dir)
	return dir
}

func writeIn(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProofLevelFlagRecordsThatLevelAndVerifyLevelChecksIt(t *testing.T) {
	proofRepo(t, "fast true\nfull true\ndeep true\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"proof", "--level", "full"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "full pass recorded") {
		t.Fatalf("proof --level full: exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if code := run([]string{"proof", "verify", "HEAD"}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify fast after full: exit %d", code)
	}
	if code := run([]string{"proof", "verify", "--level", "full", "HEAD"}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify full after full: exit %d", code)
	}
	stderr.Reset()
	if code := run([]string{"proof", "verify", "--level", "deep"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "level deep or higher") {
		t.Fatalf("verify deep after full: exit %d, stderr %q", code, stderr.String())
	}
}

func TestProofRefusesAnUnknownLevelAsAUsageError(t *testing.T) {
	proofRepo(t, "true\n")
	var stdout, stderr bytes.Buffer
	for _, args := range [][]string{
		{"proof", "--level", "slow"},
		{"proof", "verify", "--level", "slow"},
		{"proof", "extra"},
		{"proof", "red"},
	} {
		if code := run(args, &stdout, &stderr); code != 2 {
			t.Fatalf("%v: exit %d, want 2", args, code)
		}
	}
}

func TestProofRedRecordsAFailingTestAndRefusesOneThatPassesBeforeTheFix(t *testing.T) {
	dir := proofRepo(t, "sh check.sh\n")
	writeIn(t, dir, "code.sh", "exit 0\n")
	writeIn(t, dir, "check.sh", "true\n")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "fix with a test that proves nothing")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"proof", "red", "check.sh"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "do not prove the bug") {
		t.Fatalf("red on a test that passes before the fix: exit %d, stderr %q", code, stderr.String())
	}
	if code := run([]string{"proof", "verify", "--red"}, &stdout, &stderr); code != 1 {
		t.Fatalf("verify --red with no red proof: exit %d, want 1", code)
	}

	writeIn(t, dir, "check.sh", "sh code.sh\n")
	gitIn(t, dir, "commit", "-qam", "a test that fails on the bug")
	if code := run([]string{"proof", "red", "--base", "HEAD~2", "check.sh"}, &stdout, &stderr); code != 0 {
		t.Fatalf("red: exit %d, stderr %q", code, stderr.String())
	}
	stdout.Reset()
	if code := run([]string{"proof", "verify", "--red", "HEAD"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "has a red proof") {
		t.Fatalf("verify --red: exit %d, stdout %q", code, stdout.String())
	}
}
