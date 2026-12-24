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
