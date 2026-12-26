package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func verdictRepo(t *testing.T) string {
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
		gitIn(t, dir, args...)
	}
	return dir
}

func reasonsFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reasons")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerdictRecordThenVerifyAndShowExitZeroAndAnOtherTreeExitsOne(t *testing.T) {
	dir := verdictRepo(t)
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"verdict", "verify"}, &stdout, &stderr); code != 1 {
		t.Fatalf("verify before a verdict: exit %d, want 1", code)
	}
	if code := run([]string{"verdict", "show"}, &stdout, &stderr); code != 1 {
		t.Fatalf("show before a verdict: exit %d, want 1", code)
	}
	if code := run([]string{"verdict", "record", "accepted", "--item", "issue-7", "--by", "verifier", "--reasons", reasonsFile(t, "fine\n")}, &stdout, &stderr); code != 0 {
		t.Fatalf("record: exit %d; stderr %q", code, stderr.String())
	}
	if code := run([]string{"verdict", "verify", "--item", "issue-7", "HEAD"}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify: exit %d; stderr %q", code, stderr.String())
	}
	stdout.Reset()
	if code := run([]string{"verdict", "show"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "reason 0001 fine") {
		t.Fatalf("show: exit %d, stdout %q", code, stdout.String())
	}
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "same tree")
	if code := run([]string{"verdict", "verify"}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify an empty commit on the same tree: exit %d", code)
	}
	if err := os.WriteFile("change.txt", []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "change")
	if code := run([]string{"verdict", "verify"}, &stdout, &stderr); code != 1 {
		t.Fatalf("verify a new tree: exit %d, want 1", code)
	}
}

func TestVerdictRecordRejectedTwiceExitsThreeWithTheStopCaseAndStillRecords(t *testing.T) {
	dir := verdictRepo(t)
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	reject := []string{"verdict", "record", "rejected", "--item", "issue-7", "--by", "verifier", "--reasons", reasonsFile(t, "gap\n")}
	if code := run(reject, &stdout, &stderr); code != 0 {
		t.Fatalf("first rejection: exit %d, want 0; stderr %q", code, stderr.String())
	}
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "same tree")
	if code := run(reject, &stdout, &stderr); code != 0 {
		t.Fatalf("rejecting the same tree again: exit %d, want 0", code)
	}
	if err := os.WriteFile("fix.txt", []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "second try")
	stderr.Reset()
	if code := run(reject, &stdout, &stderr); code != 3 {
		t.Fatalf("second rejected tree: exit %d, want 3", code)
	}
	if got, want := stderr.String(), "atlas verdict: issue-7 rejected twice; stop case attack-the-premise: ask the owner before another fix\n"; got != want {
		t.Fatalf("stderr %q, want %q", got, want)
	}
	stdout.Reset()
	if code := run([]string{"verdict", "rejections", "--item", "issue-7"}, &stdout, &stderr); code != 0 || stdout.String() != "2\n" {
		t.Fatalf("rejections: exit %d, stdout %q; want 2", code, stdout.String())
	}
	if code := run([]string{"verdict", "show"}, &stdout, &stderr); code != 0 {
		t.Fatalf("show after the stop case: exit %d; the record was not written", code)
	}
}

func TestVerdictRecordWithoutItemByOrReasonsIsAUsageError(t *testing.T) {
	t.Chdir(verdictRepo(t))
	reasons := reasonsFile(t, "fine\n")
	for name, args := range map[string][]string{
		"no item":        {"verdict", "record", "accepted", "--by", "verifier", "--reasons", reasons},
		"no agent":       {"verdict", "record", "accepted", "--item", "issue-7", "--reasons", reasons},
		"no reasons":     {"verdict", "record", "accepted", "--item", "issue-7", "--by", "verifier"},
		"unknown result": {"verdict", "record", "maybe", "--item", "issue-7", "--by", "verifier", "--reasons", reasons},
		"no result":      {"verdict", "record"},
		"two revs":       {"verdict", "verify", "HEAD", "HEAD"},
		"no subcommand":  {"verdict"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(args, &stdout, &stderr); code != 2 {
				t.Fatalf("exit %d, want 2", code)
			}
		})
	}
}
