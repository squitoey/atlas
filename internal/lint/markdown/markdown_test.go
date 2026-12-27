package markdown_test

import (
	"testing"

	"github.com/squitoey/atlas/internal/lint/markdown"
	"github.com/squitoey/atlas/internal/lint/rule"
)

func TestRefusesMarkdownOutsideTheAllowlistBecauseItDriftsFromTheCode(t *testing.T) {
	r := markdown.New([]string{"docs/*.md"})
	for _, f := range []rule.File{
		{Path: "PLAN.md"},
		{Path: "notes.markdown"},
		{Path: "internal/lint/README.md"},
		{Path: "docs/deep/guide.md"},
		{Path: "CLAUDE.md"},
		{Path: "plugin/notes.md"},
		{Path: "Changelog.MD"},
	} {
		findings := r.Check(f)
		if len(findings) != 1 || findings[0].Rule != markdown.ID || findings[0].Message != markdown.Message || findings[0].Path != f.Path {
			t.Errorf("%s: findings %+v, want one %q finding", f.Path, findings, markdown.ID)
		}
	}
}

func TestAllowsTheRootDocsTheAgentSymlinkSkillAndAgentFilesAndRepoGlobs(t *testing.T) {
	r := markdown.New([]string{"docs/*.md"})
	for _, f := range []rule.File{
		{Path: "README.md"},
		{Path: "AGENTS.md"},
		{Path: "CLAUDE.md", Symlink: true},
		{Path: "plugin/skills/tdd/SKILL.md"},
		{Path: "plugin/agents/verifier.md"},
		{Path: "docs/guide.md"},
		{Path: "main.go"},
	} {
		if findings := r.Check(f); len(findings) != 0 {
			t.Errorf("%s: findings %+v, want none", f.Path, findings)
		}
	}
}

func TestADoubleStarGlobCrossesZeroOrMoreFoldersWhileAStarStaysInOne(t *testing.T) {
	r := markdown.New([]string{"guides/**/*.md", "notes/*.md"})
	for _, path := range []string{"guides/a.md", "guides/x/a.md", "guides/x/y/z/a.md"} {
		if findings := r.Check(rule.File{Path: path}); len(findings) != 0 {
			t.Errorf("%s: findings %+v, want none", path, findings)
		}
	}
	for _, path := range []string{"notes/x/a.md", "other/guides/a.md", "guides.md"} {
		if findings := r.Check(rule.File{Path: path}); len(findings) != 1 {
			t.Errorf("%s: findings %+v, want one", path, findings)
		}
	}
}

func TestValidGlobAcceptsDoubleStarSegmentsAndRefusesMalformedOnes(t *testing.T) {
	for _, glob := range []string{"a/**/*.md", "**/*.md", "a/**", "docs/*.md"} {
		if err := markdown.ValidGlob(glob); err != nil {
			t.Errorf("%s: %v, want valid", glob, err)
		}
	}
	for _, glob := range []string{"docs/[.md", "**/[.md"} {
		if err := markdown.ValidGlob(glob); err == nil {
			t.Errorf("%s: valid, want an error", glob)
		}
	}
}

func TestARepoGlobAllowsARegularFileClaudeMdThatWouldOtherwiseNeedToBeASymlink(t *testing.T) {
	file := rule.File{Path: "CLAUDE.md", Src: []byte("# claude\n")}
	if findings := markdown.New(nil).Check(file); len(findings) != 1 {
		t.Errorf("without a glob: findings %+v, want one", findings)
	}
	if findings := markdown.New([]string{"CLAUDE.md"}).Check(file); len(findings) != 0 {
		t.Errorf("with a glob: findings %+v, want none", findings)
	}
}

func TestAllowsClaudeAndAgentsSkillAgentAndCommandFilesByDefault(t *testing.T) {
	r := markdown.New(nil)
	for _, path := range []string{
		".claude/skills/review/SKILL.md",
		".claude/skills/review/checklist.md",
		".claude/skills/review/features/deep/login.md",
		".claude/agents/verifier.md",
		".claude/commands/ship.md",
		".agents/skills/review/SKILL.md",
		".agents/skills/review/checklist.md",
	} {
		if findings := r.Check(rule.File{Path: path}); len(findings) != 0 {
			t.Errorf("%s: findings %+v, want none", path, findings)
		}
	}
}

func TestRefusesMarkdownNearTheClaudeAndAgentsFoldersButOutsideTheirFixedPlaces(t *testing.T) {
	r := markdown.New(nil)
	for _, path := range []string{
		".claude/notes.md",
		".claude/skills/notes.md",
		".claude/agents/old/verifier.md",
		".claude/commands/team/ship.md",
		".agents/notes.md",
		".agents/skills/notes.md",
		".agents/skills/review/deep/notes.md",
	} {
		if findings := r.Check(rule.File{Path: path}); len(findings) != 1 {
			t.Errorf("%s: findings %+v, want one", path, findings)
		}
	}
}
