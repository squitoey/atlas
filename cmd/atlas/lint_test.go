package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/lint/baseline"
	"github.com/squitoey/atlas/internal/lint/nocomments"
	"github.com/squitoey/atlas/internal/lint/shellcheck"
)

func lintRepo(t *testing.T) {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields(string(out)) {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	t.Chdir(dir)
}

func writeFile(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func lintOnce(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(append([]string{"lint"}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestLintBaselineLetsARepoAdoptAtlasAndFailsOnlyOnGrowth(t *testing.T) {
	lintRepo(t)
	writeFile(t, "src/a.ts", "// one\nexport const a = 1;\n// two\n")
	writeFile(t, "src/b.ts", "export const b = 1;\n")

	if code, _, _ := lintOnce(t); code != 1 {
		t.Fatalf("without a baseline: exit %d, want 1", code)
	}
	code, stdout, _ := lintOnce(t, "--baseline-write")
	if code != 0 || stdout != "atlas lint: "+baseline.Path+" records 2 finding(s)\n" {
		t.Fatalf("baseline write: exit %d, stdout %q", code, stdout)
	}
	body, err := os.ReadFile(baseline.Path)
	if err != nil || string(body) != "src/a.ts\tno-comments\t2\n" {
		t.Fatalf("baseline %q %v", body, err)
	}
	if code, stdout, stderr := lintOnce(t); code != 0 || stdout != "" {
		t.Fatalf("at the baseline: exit %d, stdout %q stderr %q", code, stdout, stderr)
	}

	writeFile(t, "src/b.ts", "// new\nexport const b = 1;\n")
	code, stdout, stderr := lintOnce(t)
	if want := "src/b.ts:1: no-comments: " + nocomments.Message + "\n"; code != 1 || stdout != want {
		t.Fatalf("new finding: exit %d, stdout %q, want %q", code, stdout, want)
	}
	if !strings.Contains(stderr, "1 finding(s) over "+baseline.Path) {
		t.Fatalf("stderr %q, want the count over the baseline", stderr)
	}

	writeFile(t, "src/b.ts", "export const b = 1;\n")
	writeFile(t, "src/a.ts", "// one\n// more\n// most\nexport const a = 1;\n")
	if code, stdout, _ := lintOnce(t); code != 1 || strings.Count(stdout, "src/a.ts:") != 3 {
		t.Fatalf("grown count: exit %d, stdout %q, want every finding of the grown entry", code, stdout)
	}

	writeFile(t, "src/a.ts", "export const a = 1;\n// one\n")
	code, stdout, _ = lintOnce(t)
	if want := "baseline can shrink: src/a.ts no-comments 2 -> 1; run atlas lint --baseline-write\n"; code != 0 || stdout != want {
		t.Fatalf("shrunk: exit %d, stdout %q, want %q", code, stdout, want)
	}
}

func TestLintRefusesABrokenBaselineAndUnknownFlags(t *testing.T) {
	lintRepo(t)
	writeFile(t, baseline.Path, "src/a.ts\tno-comments\n")
	if code, _, stderr := lintOnce(t); code != 2 || !strings.Contains(stderr, baseline.Path+":1:") {
		t.Fatalf("broken baseline: exit %d, stderr %q", code, stderr)
	}
	if code, _, stderr := lintOnce(t, "--baseline"); code != 2 || !strings.Contains(stderr, "usage:") {
		t.Fatalf("unknown flag: exit %d, stderr %q", code, stderr)
	}
}

func pathWithGitOnly(t *testing.T) {
	t.Helper()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(gitBin, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestLintWithoutShellcheckPrintsOneSkipNoticeOnStderrAndPasses(t *testing.T) {
	lintRepo(t)
	pathWithGitOnly(t)
	writeFile(t, "a.sh", "#!/bin/sh\necho $1\n")
	writeFile(t, "b.sh", "#!/bin/sh\necho $1\n")
	code, stdout, stderr := lintOnce(t)
	if code != 0 || stdout != "" || stderr != shellcheck.SkipMessage+"\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestLintWithoutShellcheckFailsWhenTheRepoRequiresIt(t *testing.T) {
	lintRepo(t)
	pathWithGitOnly(t)
	writeFile(t, shellcheck.Config, shellcheck.Required+"\n")
	writeFile(t, "a.sh", "#!/bin/sh\necho \"$1\"\n")
	if code, _, stderr := lintOnce(t); code != 2 || !strings.Contains(stderr, shellcheck.MissingPrefix) {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestLintBaselineCoversShellcheckFindings(t *testing.T) {
	if _, err := exec.LookPath(shellcheck.Binary); err != nil {
		t.Skip("shellcheck is not installed")
	}
	lintRepo(t)
	writeFile(t, "a.sh", "#!/bin/sh\nfor f in $(ls); do echo \"$f\"; done\n")
	if code, stdout, _ := lintOnce(t); code != 1 || !strings.HasPrefix(stdout, "a.sh:2: shellcheck: SC2045") {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
	if code, _, _ := lintOnce(t, "--baseline-write"); code != 0 {
		t.Fatalf("baseline write: exit %d", code)
	}
	if code, stdout, stderr := lintOnce(t); code != 0 || stdout != "" {
		t.Fatalf("at the baseline: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
