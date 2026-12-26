package guard

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

const (
	ProductionList = ".atlas/production"
	DirectPushList = ".atlas/direct-push"
)

type Decision struct {
	Deny   bool
	Rule   string
	Reason string
}

var (
	Unreadable  = Decision{Deny: true, Rule: "unreadable", Reason: "the guard cannot parse this command, so it refuses it; write it as plainer shell"}
	NoMerge     = Decision{Deny: true, Rule: "no-merge", Reason: "use atlas merge, which merges only when every gate holds at the pull request head and names each gate that is missing"}
	NoPushMain  = Decision{Deny: true, Rule: "no-merge", Reason: "pushing to main or master skips review; push a branch and open a pull request"}
	NoStash     = Decision{Deny: true, Rule: "no-stash", Reason: "git stash is shared by every worktree and agent; commit work in progress on a branch instead"}
	NoPrune     = Decision{Deny: true, Rule: "no-docker-prune", Reason: "docker prune removes containers, images and volumes that are not yours; remove your own by name"}
	GuardedRm   = Decision{Deny: true, Rule: "guarded-rm", Reason: "rm with an unguarded variable can delete the wrong tree; use \"${VAR:?}\" or a literal path"}
	NoHeredoc   = Decision{Deny: true, Rule: "no-heredoc", Reason: "an inline heredoc hides what runs; write the script to a file and run the file"}
	NoProdTouch = Decision{Deny: true, Rule: "no-production", Reason: "this command names a production host or service listed in " + ProductionList + "; production changes go through the deploy, not an agent"}
)

var (
	wrappers        = []string{"sudo", "env", "command", "nohup", "time", "exec"}
	shells          = []string{"bash", "sh", "zsh"}
	mergeAPI        = regexp.MustCompile(`pulls/[0-9]+/merge`)
	protected       = []string{"main", "master"}
	movers          = []string{"cd", "pushd", "popd"}
	defaultBranches = []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master"}
	gitLocation     = []string{"GIT_DIR", "GIT_WORK_TREE"}
	rewrites        = []string{"--force", "--force-with-lease", "--delete", "--mirror", "--prune"}
)

func Check(command, dir string, production []string) Decision {
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil {
		return Unreadable
	}
	c := &checker{dir: dir, production: production}
	c.walk(file)
	if c.d.Deny {
		return c.d
	}
	lower := strings.ToLower(command)
	for _, entry := range production {
		if strings.Contains(lower, strings.ToLower(entry)) {
			return NoProdTouch
		}
	}
	return Decision{}
}

type checker struct {
	dir        string
	production []string
	d          Decision
}

func (c *checker) walk(root syntax.Node) {
	syntax.Walk(root, func(node syntax.Node) bool {
		if c.d.Deny {
			return false
		}
		switch n := node.(type) {
		case *syntax.Redirect:
			if n.Op == syntax.Hdoc || n.Op == syntax.DashHdoc {
				c.d = NoHeredoc
			}
		case *syntax.BinaryCmd:
			if n.Op == syntax.AndStmt {
				c.chain(n)
				return false
			}
		case *syntax.CallExpr:
			c.d = c.call(n)
		}
		return !c.d.Deny
	})
}

func (c *checker) chain(n *syntax.BinaryCmd) {
	moved := false
	for _, stmt := range andChain(n) {
		if c.d.Deny {
			return
		}
		if target, ok := cdTarget(stmt); ok {
			c.dir = resolve(c.dir, target)
			moved = true
			continue
		}
		c.walk(stmt)
	}
	if moved {
		c.dir = ""
	}
}

func andChain(n *syntax.BinaryCmd) []*syntax.Stmt {
	var out []*syntax.Stmt
	for _, s := range []*syntax.Stmt{n.X, n.Y} {
		if b, ok := s.Cmd.(*syntax.BinaryCmd); ok && b.Op == syntax.AndStmt && !s.Negated && !s.Background && len(s.Redirs) == 0 {
			out = append(out, andChain(b)...)
			continue
		}
		out = append(out, s)
	}
	return out
}

func cdTarget(s *syntax.Stmt) (string, bool) {
	ce, ok := s.Cmd.(*syntax.CallExpr)
	if !ok || s.Negated || s.Background || len(ce.Assigns) > 0 || len(ce.Args) == 0 {
		return "", false
	}
	if name, _ := literal(ce.Args[0]); name != "cd" {
		return "", false
	}
	if len(ce.Args) != 2 {
		return "", true
	}
	target, _ := literal(ce.Args[1])
	return target, true
}

func resolve(base, path string) string {
	switch {
	case path == "" || strings.HasPrefix(path, "-") || strings.HasPrefix(path, "~"):
		return ""
	case filepath.IsAbs(path):
		return filepath.Clean(path)
	case base == "":
		return ""
	}
	return filepath.Join(base, path)
}

func (c *checker) call(n *syntax.CallExpr) Decision {
	dir := c.dir
	for _, a := range n.Assigns {
		if a.Name != nil && slices.Contains(gitLocation, a.Name.Value) {
			dir = ""
		}
	}
	words := unwrap(n.Args)
	for _, w := range n.Args[:len(n.Args)-len(words)] {
		prefix, _ := literal(w)
		if slices.ContainsFunc(gitLocation, func(v string) bool { return strings.HasPrefix(prefix, v+"=") }) {
			dir = ""
		}
	}
	if len(words) == 0 {
		return Decision{}
	}
	name, _ := literal(words[0])
	args := words[1:]
	switch {
	case slices.Contains(movers, name):
		c.dir = ""
	case name == "git":
		return git(args, dir)
	case name == "gh":
		return gh(args)
	case name == "docker":
		if slices.Contains(literals(args), "prune") {
			return NoPrune
		}
	case name == "rm":
		return rm(args)
	case slices.Contains(shells, name):
		return shell(args, c.dir, c.production)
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

func git(args []*syntax.Word, dir string) Decision {
	for len(args) > 0 {
		a, ok := literal(args[0])
		if !ok {
			dir = ""
			args = args[1:]
			continue
		}
		if !strings.HasPrefix(a, "-") {
			break
		}
		switch {
		case a == "-C" && len(args) > 1:
			path, _ := literal(args[1])
			dir = resolve(dir, path)
			args = args[1:]
		case a == "--git-dir" || a == "--work-tree":
			dir = ""
			args = args[1:]
		case a == "-c":
			args = args[1:]
		case strings.HasPrefix(a, "--git-dir=") || strings.HasPrefix(a, "--work-tree="):
			dir = ""
		}
		if len(args) > 0 {
			args = args[1:]
		}
	}
	rest := literals(args)
	if len(rest) == 0 {
		return Decision{}
	}
	switch rest[0] {
	case "stash":
		if len(rest) == 1 || (rest[1] != "list" && rest[1] != "show") {
			return NoStash
		}
	case "push":
		return push(rest[1:], dir)
	}
	return Decision{}
}

func push(args []string, dir string) Decision {
	var refs []string
	rewriting := false
	for _, a := range args {
		switch {
		case slices.ContainsFunc(rewrites, func(r string) bool { return a == r || strings.HasPrefix(a, r+"=") }):
			rewriting = true
		case strings.HasPrefix(a, "--"):
		case strings.HasPrefix(a, "-"):
			rewriting = rewriting || strings.ContainsAny(a[1:], "fd")
		default:
			refs = append(refs, a)
		}
	}
	if len(refs) < 2 {
		return Decision{}
	}
	for _, ref := range refs[1:] {
		forced := strings.HasPrefix(ref, "+")
		src, dst, found := strings.Cut(strings.TrimPrefix(ref, "+"), ":")
		if !found {
			dst = src
		}
		dst = strings.TrimPrefix(dst, "refs/heads/")
		if !slices.Contains(protected, dst) {
			continue
		}
		if rewriting || forced || (found && src == "") {
			return NoPushMain
		}
		if d := directPush(dir, dst); d.Deny {
			return d
		}
	}
	return Decision{}
}

func directPush(dir, branch string) Decision {
	root, ok := repositoryRoot(dir)
	if !ok {
		return NoPushMain
	}
	ref, body, ok := publishedList(root)
	if !ok {
		return NoPushMain
	}
	for line := range strings.Lines(body) {
		if strings.TrimSpace(line) == branch {
			return Decision{}
		}
	}
	return Decision{Deny: true, Rule: NoPushMain.Rule, Reason: NoPushMain.Reason + "; " + DirectPushList + " on " + ref + " in " + root + " does not list " + branch}
}

func publishedList(root string) (string, string, bool) {
	env, ok := withoutRepositoryEnv(root)
	if !ok {
		return "", "", false
	}
	for _, ref := range defaultBranches {
		if _, ok := gitOutput(root, env, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); !ok {
			continue
		}
		body, ok := gitOutput(root, env, "cat-file", "blob", ref+":"+DirectPushList)
		return ref, body, ok
	}
	return "", "", false
}

func withoutRepositoryEnv(root string) ([]string, bool) {
	names, ok := gitOutput(root, os.Environ(), "rev-parse", "--local-env-vars")
	if !ok {
		return nil, false
	}
	local := strings.Fields(names)
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !slices.Contains(local, name) {
			env = append(env, kv)
		}
	}
	return env, true
}

func gitOutput(dir string, env []string, args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.Output()
	return string(out), err == nil
}

func repositoryRoot(dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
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

func shell(args []*syntax.Word, dir string, production []string) Decision {
	for i, w := range args {
		if a, _ := literal(w); a == "-c" && i+1 < len(args) {
			if script, ok := literal(args[i+1]); ok {
				return Check(script, dir, production)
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
