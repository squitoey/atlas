package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/guard"
)

func TestGuardDeniesWithAPreToolUseDecisionNamingTheRule(t *testing.T) {
	var stdout bytes.Buffer
	in := `{"tool_name":"Bash","tool_input":{"command":"gh pr merge 3"},"cwd":"` + t.TempDir() + `"}`
	if code := runGuard(strings.NewReader(in), &stdout); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	want := `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"atlas guard no-merge: ` + guard.NoMerge.Reason + `"}}` + "\n"
	if got := stdout.String(); got != want {
		t.Fatalf("stdout %q, want %q", got, want)
	}
}

func TestGuardStaysSilentWhenItAllowsSoNormalPermissionsStillApply(t *testing.T) {
	for _, in := range []string{
		`{"tool_name":"Bash","tool_input":{"command":"go test ./..."},"cwd":"` + t.TempDir() + `"}`,
		`{"tool_name":"Edit","tool_input":{"file_path":"x"}}`,
	} {
		var stdout bytes.Buffer
		if code := runGuard(strings.NewReader(in), &stdout); code != 0 || stdout.Len() != 0 {
			t.Fatalf("%s: exit %d, stdout %q; want 0 and nothing", in, code, stdout.String())
		}
	}
}

func TestGuardRefusesInputItCannotReadBecauseItFailsClosed(t *testing.T) {
	var stdout bytes.Buffer
	if code := runGuard(strings.NewReader("not json"), &stdout); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), `"permissionDecision":"deny"`) {
		t.Fatalf("stdout %q, want a deny decision", stdout.String())
	}
}

func isolatedGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	names, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	local := strings.Fields(string(names))
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !slices.Contains(local, name) && !strings.HasPrefix(name, "GIT_CONFIG") {
			env = append(env, kv)
		}
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	env = append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=", "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=")
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestGuardReadsTheDirectPushListFromTheSessionRepository(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, guard.DirectPushList), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	isolatedGit(t, dir, "init", "-q", "-b", "main")
	isolatedGit(t, dir, "add", "-A")
	isolatedGit(t, dir, "commit", "-q", "-m", "list")
	isolatedGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	for _, tc := range []struct{ cwd, want string }{
		{dir, ""},
		{t.TempDir(), "atlas guard no-merge"},
	} {
		var stdout bytes.Buffer
		in := `{"tool_name":"Bash","tool_input":{"command":"git push origin main"},"cwd":"` + tc.cwd + `"}`
		runGuard(strings.NewReader(in), &stdout)
		if got := stdout.String(); (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
			t.Fatalf("cwd %s: stdout %q, want %q", tc.cwd, got, tc.want)
		}
	}
}

func TestGuardReadsTheProductionListFromTheSessionDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, guard.ProductionList), []byte("db.prod.internal\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	in := `{"tool_name":"Bash","tool_input":{"command":"psql -h db.prod.internal"},"cwd":"` + dir + `"}`
	runGuard(strings.NewReader(in), &stdout)
	if !strings.Contains(stdout.String(), "atlas guard no-production") {
		t.Fatalf("stdout %q, want a no-production deny", stdout.String())
	}
}
