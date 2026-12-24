package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/terms"
)

func TestTermsMessageReportsTheTermNumberNeverTheTermBecauseCILogsArePublic(t *testing.T) {
	t.Setenv(terms.EnvList, "acme\nsecret-host\n")
	path := filepath.Join(t.TempDir(), "msg")
	if err := os.WriteFile(path, []byte("fix\n\ndeploy to secret-host\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"terms", "message", path}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if got, want := stdout.String(), "commit message:3: private term #2\n"; got != want {
		t.Fatalf("stdout %q, want %q", got, want)
	}
	if strings.Contains(stdout.String()+stderr.String(), "secret-host") {
		t.Fatal("output names the private term")
	}
}

func TestTermsMessagePassesCleanText(t *testing.T) {
	t.Setenv(terms.EnvList, "acme\n")
	path := filepath.Join(t.TempDir(), "msg")
	if err := os.WriteFile(path, []byte("clean\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"terms", "message", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, stderr.String())
	}
}

func TestTermsRefusesToRunWithoutAListSoNothingSlipsThrough(t *testing.T) {
	t.Setenv(terms.EnvList, "")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"terms", "history"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestUnknownCommandPrintsUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"nope"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("stderr %q has no usage", stderr.String())
	}
}
