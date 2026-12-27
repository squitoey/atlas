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

var agentToolGlobs = []string{
	".claude/skills/*/**/*.md",
	".claude/agents/*.md",
	".claude/commands/*.md",
	".agents/skills/*/*.md",
}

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
	case strings.HasPrefix(f.Path, "plugin/") && path.Base(f.Path) == "SKILL.md":
		return true
	case strings.HasPrefix(f.Path, "plugin/") && path.Base(path.Dir(f.Path)) == "agents":
		return true
	case matchesAny(r.extra, f.Path):
		return true
	case f.Path == "CLAUDE.md":
		return f.Symlink
	}
	return matchesAny(agentToolGlobs, f.Path)
}

func matchesAny(globs []string, name string) bool {
	for _, glob := range globs {
		if Match(glob, name) {
			return true
		}
	}
	return false
}

func ValidGlob(glob string) error {
	for _, part := range strings.Split(glob, "/") {
		if part == "**" {
			continue
		}
		if _, err := path.Match(part, ""); err != nil {
			return err
		}
	}
	return nil
}

func Match(glob, name string) bool {
	return matchParts(strings.Split(glob, "/"), strings.Split(name, "/"))
}

func matchParts(glob, name []string) bool {
	if len(glob) == 0 {
		return len(name) == 0
	}
	if glob[0] == "**" {
		for i := 0; i <= len(name); i++ {
			if matchParts(glob[1:], name[i:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, _ := path.Match(glob[0], name[0])
	return ok && matchParts(glob[1:], name[1:])
}
