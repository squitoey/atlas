package lint_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/lint"
)

func TestRunChecksTrackedAndNewFilesButNotIgnoredOrTestdataOnes(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, ".gitignore", "build/\n")
	write(t, dir, "tracked.go", "package a\n\n// note\nvar A int\n")
	write(t, dir, "PLAN.md", "# plan\n")
	git(t, dir, "add", ".")
	write(t, dir, "untracked.md", "# new\n")
	write(t, dir, "build/out.md", "# ignored\n")
	write(t, dir, "internal/x/testdata/fixture.md", "# fixture\n")
	write(t, dir, "internal/x/testdata/fixture.go", "// fixture\npackage x\n")
	if got, want := report(t, dir), []string{
		"PLAN.md:1:markdown-allowlist",
		"tracked.go:3:no-comments",
		"untracked.md:1:markdown-allowlist",
	}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestRunAppliesTheTypeScriptAndJavaRulesAcrossTheRepoButSkipsNodeModules(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "tsconfig.json", `{"extends": "./node_modules/atlas/configs/tsconfig.strict.json"}`)
	write(t, dir, "web/tsconfig.json", `{"compilerOptions": {"strict": true}}`)
	write(t, dir, "web/old.ts", "/** @deprecated use fresh */\nexport function stale() {}\n")
	write(t, dir, "web/use.ts", "import { stale } from './old';\nstale();\n")
	write(t, dir, "web/use.test.ts", "vi.mock('./use');\nit('runs', () => {});\n")
	write(t, dir, "web/cast.ts", "export const x = y as any; // why\n")
	write(t, dir, "node_modules/dep/index.ts", "// vendored\nexport const v: any = stale();\n")
	write(t, dir, "src/test/java/ShopTest.java", "class ShopTest { Shop s = mock(Shop.class); @Test void a() { s.run(); } }\n")
	got := report(t, dir)
	want := []string{
		"src/test/java/ShopTest.java:1:test-behavior",
		"src/test/java/ShopTest.java:1:test-behavior",
		"web/cast.ts:1:no-comments",
		"web/cast.ts:1:strict-typescript",
		"web/tsconfig.json:1:strict-typescript",
		"web/tsconfig.json:1:strict-typescript",
		"web/tsconfig.json:1:strict-typescript",
		"web/tsconfig.json:1:strict-typescript",
		"web/tsconfig.json:1:strict-typescript",
		"web/use.test.ts:1:test-behavior",
		"web/use.test.ts:1:test-behavior",
		"web/use.ts:1:deprecated-callers",
		"web/use.ts:2:deprecated-callers",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestRunAllowsTheRepoGlobsAndTheClaudeSymlink(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, lint.MarkdownAllowlist, "docs/*.md\n\n")
	write(t, dir, "docs/guide.md", "# guide\n")
	write(t, dir, "AGENTS.md", "# agents\n")
	if err := os.Symlink("AGENTS.md", filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if got := report(t, dir); len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestRunAllowsADoubleStarRepoGlobAndARegularFileClaudeMdTheAllowlistNames(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, lint.MarkdownAllowlist, "guides/**/*.md\nCLAUDE.md\n")
	write(t, dir, "guides/a/b/c.md", "# guide\n")
	write(t, dir, "CLAUDE.md", "# claude\n")
	write(t, dir, ".claude/skills/review/features/login.md", "# login\n")
	if got := report(t, dir); len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestRunRefusesARegularFileClaudeMdTheAllowlistDoesNotName(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "CLAUDE.md", "# claude\n")
	if got, want := report(t, dir), []string{"CLAUDE.md:1:markdown-allowlist"}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestRunRefusesABadDoubleStarAllowlistPattern(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, lint.MarkdownAllowlist, "guides/**/[.md\n")
	if _, err := lint.Run(dir); err == nil || !strings.Contains(err.Error(), "bad pattern") {
		t.Fatalf("err %v, want a bad pattern error", err)
	}
}

func TestRunRefusesABadAllowlistPatternInsteadOfIgnoringIt(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, lint.MarkdownAllowlist, "docs/[.md\n")
	if _, err := lint.Run(dir); err == nil || !strings.Contains(err.Error(), "bad pattern") {
		t.Fatalf("err %v, want a bad pattern error", err)
	}
}

func report(t *testing.T, dir string) []string {
	t.Helper()
	findings, err := lint.Run(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(findings))
	for _, f := range findings {
		got = append(got, f.Path+":"+strconv.Itoa(f.Line)+":"+f.Rule)
	}
	slices.Sort(got)
	return got
}

func newRepo(t *testing.T) string {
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
	git(t, dir, "init", "-q", "-b", "main")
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

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
