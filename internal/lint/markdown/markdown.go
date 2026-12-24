package markdown

import (
	"path"
	"strings"

	"github.com/squitoey/atlas/internal/lint/rule"
)

const (
	ID      = "markdown-allowlist"
	Message = "markdown drifts from the code; put a rule's reason in its lint message, a behavior's reason in its test name, and history in commit messages"
)

type Rule struct {
	extra []string
}

func New(extra []string) Rule {
	return Rule{extra: extra}
}

func (r Rule) Check(f rule.File) []rule.Finding {
	if !isMarkdown(f.Path) || r.allowed(f) {
		return nil
	}
	return []rule.Finding{{Path: f.Path, Line: 1, Rule: ID, Message: Message}}
}

func isMarkdown(p string) bool {
	ext := strings.ToLower(path.Ext(p))
	return ext == ".md" || ext == ".markdown"
}

func (r Rule) allowed(f rule.File) bool {
	switch {
	case f.Path == "README.md", f.Path == "AGENTS.md":
		return true
	case f.Path == "CLAUDE.md":
		return f.Symlink
	case strings.HasPrefix(f.Path, "plugin/") && path.Base(f.Path) == "SKILL.md":
		return true
	case strings.HasPrefix(f.Path, "plugin/") && path.Base(path.Dir(f.Path)) == "agents":
		return true
	}
	for _, glob := range r.extra {
		if ok, _ := path.Match(glob, f.Path); ok {
			return true
		}
	}
	return false
}
