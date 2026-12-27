package shellcheck_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/lint/rule"
	"github.com/squitoey/atlas/internal/lint/shellcheck"
)

const (
	warned = "#!/usr/bin/env bash\nfor f in $(ls); do echo \"$f\"; done\n"
	clean  = "#!/usr/bin/env bash\nset -euo pipefail\necho \"$1\"\n"
)

func scripts(t *testing.T, bodies map[string]string) (string, []rule.File) {
	t.Helper()
	dir := t.TempDir()
	files := make([]rule.File, 0, len(bodies))
	for name, body := range bodies {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, rule.File{Path: name, Src: []byte(body)})
	}
	return dir, files
}

func needShellcheck(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath(shellcheck.Binary); err != nil {
		t.Skip("shellcheck is not installed")
	}
}

func withoutShellcheck(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
}

func TestAScriptWithAShellcheckWarningFiresWithItsFileAndLine(t *testing.T) {
	needShellcheck(t)
	dir, files := scripts(t, map[string]string{"scripts/run.sh": warned})
	findings, err := shellcheck.Check(dir, files, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("findings %+v, want one", findings)
	}
	f := findings[0]
	if f.Path != "scripts/run.sh" || f.Line != 2 || f.Rule != shellcheck.ID || f.Notice || !strings.HasPrefix(f.Message, "SC2045 (") {
		t.Fatalf("finding %+v", f)
	}
}

func TestACleanScriptPasses(t *testing.T) {
	needShellcheck(t)
	dir, files := scripts(t, map[string]string{"scripts/run.sh": clean, "hooks/pre-commit": clean})
	findings, err := shellcheck.Check(dir, files, true)
	if err != nil || len(findings) != 0 {
		t.Fatalf("findings %+v, err %v; want none", findings, err)
	}
}

func TestAnExtensionlessScriptWithAShellShebangIsChecked(t *testing.T) {
	needShellcheck(t)
	dir, files := scripts(t, map[string]string{"hooks/pre-push": warned})
	findings, err := shellcheck.Check(dir, files, false)
	if err != nil || len(findings) != 1 || findings[0].Path != "hooks/pre-push" {
		t.Fatalf("findings %+v, err %v; want one in hooks/pre-push", findings, err)
	}
}

func TestMissingShellcheckSkipsWithOneNoticeWhenNotRequired(t *testing.T) {
	withoutShellcheck(t)
	dir, files := scripts(t, map[string]string{"a.sh": warned, "b.bash": warned})
	findings, err := shellcheck.Check(dir, files, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || !findings[0].Notice || !findings[0].Skipped || findings[0].Message != shellcheck.SkipMessage {
		t.Fatalf("findings %+v, want one skip notice", findings)
	}
}

func TestMissingShellcheckFailsWhenTheRepoRequiresIt(t *testing.T) {
	withoutShellcheck(t)
	dir, files := scripts(t, map[string]string{"a.sh": warned})
	if _, err := shellcheck.Check(dir, files, true); err == nil || !strings.Contains(err.Error(), shellcheck.MissingPrefix) {
		t.Fatalf("err %v, want %q", err, shellcheck.MissingPrefix)
	}
}

func TestARepoWithoutShellFilesNeedsNoShellcheck(t *testing.T) {
	withoutShellcheck(t)
	dir, files := scripts(t, map[string]string{"main.go": "package main\n", "README": "#!not a script\n"})
	findings, err := shellcheck.Check(dir, files, true)
	if err != nil || len(findings) != 0 {
		t.Fatalf("findings %+v, err %v; want none", findings, err)
	}
}

func TestIsShellPicksShellExtensionsAndShellShebangsOnly(t *testing.T) {
	cases := []struct {
		file rule.File
		want bool
	}{
		{rule.File{Path: "a.sh"}, true},
		{rule.File{Path: "a.bash"}, true},
		{rule.File{Path: "bin/x", Src: []byte("#!/bin/sh\n")}, true},
		{rule.File{Path: "bin/x", Src: []byte("#!/bin/bash -e\n")}, true},
		{rule.File{Path: "bin/x", Src: []byte("#!/usr/bin/env bash\n")}, true},
		{rule.File{Path: "bin/x", Src: []byte("#!/usr/bin/env -S dash -e\n")}, true},
		{rule.File{Path: "bin/x", Src: []byte("#!/usr/bin/env python3\n")}, false},
		{rule.File{Path: "bin/x", Src: []byte("#!/usr/bin/zsh\n")}, false},
		{rule.File{Path: "bin/x", Src: []byte("#!/bin/shell\n")}, false},
		{rule.File{Path: "bin/x", Src: []byte("echo hi\n")}, false},
		{rule.File{Path: "a.py", Src: []byte("#!/bin/sh\n")}, false},
		{rule.File{Path: "a.sh", Symlink: true}, false},
	}
	for _, c := range cases {
		if got := shellcheck.IsShell(c.file); got != c.want {
			t.Errorf("IsShell(%s %q) = %v, want %v", c.file.Path, c.file.Src, got, c.want)
		}
	}
}

func TestReadRequiredAcceptsRequiredOrNothingAndRefusesAnythingElse(t *testing.T) {
	dir := t.TempDir()
	if got, err := shellcheck.ReadRequired(dir); got || err != nil {
		t.Fatalf("no config: %v %v", got, err)
	}
	full := filepath.Join(dir, filepath.FromSlash(shellcheck.Config))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]bool{"required\n": true, "\n": false} {
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := shellcheck.ReadRequired(dir); got != want || err != nil {
			t.Fatalf("%q: %v %v, want %v", body, got, err, want)
		}
	}
	if err := os.WriteFile(full, []byte("yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := shellcheck.ReadRequired(dir); err == nil {
		t.Fatal("want an error for an unknown value")
	}
}
