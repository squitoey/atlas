package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func writeBody(t *testing.T, dir, body string) {
	t.Helper()
	p := filepath.Join(dir, "body.md")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestClaimsNamesTheFileLineAndPhraseAndExitsOne(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeBody(t, dir, "Summary.\n\nThis works for every product.\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"claims", "body.md"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1; stderr %q", code, stderr.String())
	}
	want := "body.md:3: claims: \"works for every\" is not followed by the cases checked, each with evidence\n"
	if got := stdout.String(); got != want {
		t.Fatalf("stdout %q, want %q", got, want)
	}
}

func TestClaimsPassesAClaimWithItsCasesListed(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeBody(t, dir, "Works for every size:\n- small [run](https://example.com/1)\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"claims", "body.md"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
}

func TestClaimsEnforcesTheEvidenceFolderNamedInTheRepository(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".atlas", "evidence"), []byte("proofs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeBody(t, dir, "Works for every size:\n- small `proofs/small.png`\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"claims", "body.md"}, &stdout, &stderr); code != 1 {
		t.Fatalf("missing evidence file: exit %d, want 1", code)
	}
	if err := os.MkdirAll(filepath.Join(dir, "proofs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "proofs", "small.png"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := run([]string{"claims", "body.md"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stdout %q", code, stdout.String())
	}
}

func TestClaimsExitsTwoOnAMissingFileOrBadArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := run([]string{"claims", "missing.md"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing file: exit %d, want 2", code)
	}
	if code := run([]string{"claims"}, &stdout, &stderr); code != 2 {
		t.Fatalf("no file: exit %d, want 2", code)
	}
}

func TestClaimsExitsTwoOnABadEvidenceConfig(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".atlas", "evidence"), []byte("a\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeBody(t, dir, "Clean.\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"claims", "body.md"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}
