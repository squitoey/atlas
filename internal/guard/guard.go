package guard

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

const ProductionList = ".atlas/production"

type Decision struct {
	Deny   bool
	Rule   string
	Reason string
}

var (
	Unreadable  = Decision{Deny: true, Rule: "unreadable", Reason: "the guard cannot parse this command, so it refuses it; write it as plainer shell"}
	NoMerge     = Decision{Deny: true, Rule: "no-merge", Reason: "merging is the owner's decision; open a pull request and stop"}
	NoPushMain  = Decision{Deny: true, Rule: "no-merge", Reason: "pushing to main or master skips review; push a branch and open a pull request"}
	NoStash     = Decision{Deny: true, Rule: "no-stash", Reason: "git stash is shared by every worktree and agent; commit work in progress on a branch instead"}
	NoPrune     = Decision{Deny: true, Rule: "no-docker-prune", Reason: "docker prune removes containers, images and volumes that are not yours; remove your own by name"}
	GuardedRm   = Decision{Deny: true, Rule: "guarded-rm", Reason: "rm with an unguarded variable can delete the wrong tree; use \"${VAR:?}\" or a literal path"}
	NoHeredoc   = Decision{Deny: true, Rule: "no-heredoc", Reason: "an inline heredoc hides what runs; write the script to a file and run the file"}
	NoProdTouch = Decision{Deny: true, Rule: "no-production", Reason: "this command names a production host or service listed in " + ProductionList + "; production changes go through the deploy, not an agent"}
)

var (
	wrappers  = []string{"sudo", "env", "command", "nohup", "time", "exec"}
	shells    = []string{"bash", "sh", "zsh"}
	mergeAPI  = regexp.MustCompile(`pulls/[0-9]+/merge`)
	protected = []string{"main", "master"}
)

func Check(command string, production []string) Decision {
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil {
		return Unreadable
	}
	var d Decision
	syntax.Walk(file, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.Redirect:
			if n.Op == syntax.Hdoc || n.Op == syntax.DashHdoc {
				d = NoHeredoc
			}
		case *syntax.CallExpr:
			d = call(n.Args, production)
		}
		return !d.Deny
	})
	if d.Deny {
		return d
	}
	lower := strings.ToLower(command)
	for _, entry := range production {
		if strings.Contains(lower, strings.ToLower(entry)) {
			return NoProdTouch
		}
	}
	return Decision{}
}

func call(words []*syntax.Word, production []string) Decision {
	words = unwrap(words)
	if len(words) == 0 {
		return Decision{}
	}
	name, _ := literal(words[0])
	args := words[1:]
	switch {
	case name == "git":
		return git(args)
	case name == "gh":
		return gh(args)
	case name == "docker":
		if slices.Contains(literals(args), "prune") {
			return NoPrune
		}
	case name == "rm":
		return rm(args)
	case slices.Contains(shells, name):
		return shell(args, production)
	}
	return Decision{}
}

func unwrap(words []*syntax.Word) []*syntax.Word {
	for len(words) > 0 {
		name, ok := literal(words[0])
		switch {
		case ok && slices.Contains(wrappers, name):
			words = words[1:]
		case ok && name != "" && (strings.HasPrefix(name, "-") || strings.Contains(name, "=")):
			words = words[1:]
		default:
			return words
		}
	}
	return words
}

func git(args []*syntax.Word) Decision {
	rest := literals(args)
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		if rest[0] == "-C" || rest[0] == "-c" {
			rest = rest[1:]
		}
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return Decision{}
	}
	switch rest[0] {
	case "stash":
		if len(rest) == 1 || (rest[1] != "list" && rest[1] != "show") {
			return NoStash
		}
	case "push":
		return push(rest[1:])
	}
	return Decision{}
}

func push(args []string) Decision {
	var refs []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			refs = append(refs, a)
		}
	}
	if len(refs) < 2 {
		return Decision{}
	}
	for _, ref := range refs[1:] {
		_, dst, found := strings.Cut(ref, ":")
		if !found {
			dst = ref
		}
		dst = strings.TrimPrefix(strings.TrimPrefix(dst, "+"), "refs/heads/")
		if slices.Contains(protected, dst) {
			return NoPushMain
		}
	}
	return Decision{}
}

func gh(args []*syntax.Word) Decision {
	rest := literals(args)
	var plain []string
	for _, a := range rest {
		if !strings.HasPrefix(a, "-") {
			plain = append(plain, a)
		}
	}
	if len(plain) >= 2 && plain[0] == "pr" && plain[1] == "merge" {
		return NoMerge
	}
	if len(plain) >= 1 && plain[0] == "api" {
		for _, a := range rest {
			if mergeAPI.MatchString(a) {
				return NoMerge
			}
		}
	}
	return Decision{}
}

func rm(args []*syntax.Word) Decision {
	for _, w := range args {
		if _, ok := literal(w); ok {
			continue
		}
		if !guarded(w) {
			return GuardedRm
		}
	}
	return Decision{}
}

func shell(args []*syntax.Word, production []string) Decision {
	for i, w := range args {
		if a, _ := literal(w); a == "-c" && i+1 < len(args) {
			if script, ok := literal(args[i+1]); ok {
				return Check(script, production)
			}
			return Unreadable
		}
	}
	return Decision{}
}

func guarded(w *syntax.Word) bool {
	if len(w.Parts) == 0 {
		return false
	}
	first := w.Parts[0]
	if dq, ok := first.(*syntax.DblQuoted); ok {
		if len(dq.Parts) == 0 {
			return false
		}
		first = dq.Parts[0]
	}
	pe, ok := first.(*syntax.ParamExp)
	return ok && pe.Exp != nil && pe.Exp.Op == syntax.ErrorUnsetOrNull
}

func literal(w *syntax.Word) (string, bool) {
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				lit, ok := inner.(*syntax.Lit)
				if !ok {
					return "", false
				}
				b.WriteString(lit.Value)
			}
		default:
			return "", false
		}
	}
	return b.String(), true
}

func literals(words []*syntax.Word) []string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		if s, ok := literal(w); ok {
			out = append(out, s)
		}
	}
	return out
}

func LoadProduction(dir string) ([]string, error) {
	for {
		body, err := os.ReadFile(filepath.Join(dir, ProductionList))
		if err == nil {
			var entries []string
			for line := range strings.Lines(string(body)) {
				if entry := strings.TrimSpace(line); entry != "" {
					entries = append(entries, entry)
				}
			}
			return entries, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, nil
		}
		dir = parent
	}
}
