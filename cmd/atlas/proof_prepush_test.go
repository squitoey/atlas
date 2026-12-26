package main

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestProofPrePushProvesThePushedCommitsFromStdinAndNotTheCheckout(t *testing.T) {
	dir := proofRepo(t, "test ! -e broken\n")
	pushed := strings.TrimSpace(gitOutIn(t, dir, "rev-parse", "HEAD"))
	writeIn(t, dir, "broken", "x\n")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "broken checkout")
	zero := strings.Repeat("0", 40)
	stdin := strings.NewReader("refs/heads/feature " + pushed + " refs/heads/feature " + zero + "\n")
	var stdout, stderr bytes.Buffer
	if code := runProof([]string{"--pre-push"}, stdin, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "fast pass recorded") {
		t.Fatalf("proof --pre-push: exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if code := run([]string{"proof", "verify", pushed}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify the pushed commit: exit %d", code)
	}
	if code := run([]string{"proof", "verify", "HEAD"}, &stdout, &stderr); code != 1 {
		t.Fatalf("verify the checkout, which was not pushed: exit %d, want 1", code)
	}
	stdout.Reset()
	if code := runProof([]string{"--pre-push"}, strings.NewReader(""), &stdout, &stderr); code != 0 || stdout.Len() != 0 {
		t.Fatalf("proof --pre-push with no refs: exit %d, stdout %q; want 0 and nothing proven", code, stdout.String())
	}
}

func TestProofOfARevisionSkipsATreeThatAlreadyPassed(t *testing.T) {
	proofRepo(t, "true\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"proof", "HEAD"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "fast pass recorded") {
		t.Fatalf("proof HEAD: exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	if code := run([]string{"proof", "HEAD"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "not rerun") {
		t.Fatalf("proof HEAD again: exit %d, stdout %q", code, stdout.String())
	}
}

func TestProofRefusesPrePushWithARevisionAndMoreThanOneRevision(t *testing.T) {
	proofRepo(t, "true\n")
	var stdout, stderr bytes.Buffer
	for _, args := range [][]string{
		{"--pre-push", "HEAD"},
		{"HEAD", "HEAD"},
	} {
		if code := runProof(args, strings.NewReader(""), &stdout, &stderr); code != 2 {
			t.Fatalf("proof %v: exit %d, want 2", args, code)
		}
	}
}

func gitOutIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}
