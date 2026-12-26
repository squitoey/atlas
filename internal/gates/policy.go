package gates

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/squitoey/atlas/internal/proof"
)

const (
	MergeConfig = ".atlas/merge"
	OwnersList  = ".atlas/owners"
)

var Methods = []string{"squash", "merge", "rebase"}

type levelRule struct {
	glob  string
	level proof.Level
}

type Policy struct {
	levels  []levelRule
	approve []string
	Method  string
}

func ParsePolicy(body string) (Policy, error) {
	p := Policy{Method: "squash"}
	method := false
	n := 0
	for line := range strings.Lines(body) {
		n++
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		where := fmt.Sprintf("%s:%d", MergeConfig, n)
		switch {
		case fields[0] == "level" && len(fields) == 3:
			if err := validGlob(fields[1]); err != nil {
				return Policy{}, fmt.Errorf("%s: %w", where, err)
			}
			level, err := proof.ParseLevel(fields[2])
			if err != nil {
				return Policy{}, fmt.Errorf("%s: %w", where, err)
			}
			p.levels = append(p.levels, levelRule{glob: fields[1], level: level})
		case fields[0] == "approve" && len(fields) == 2:
			if err := validGlob(fields[1]); err != nil {
				return Policy{}, fmt.Errorf("%s: %w", where, err)
			}
			p.approve = append(p.approve, fields[1])
		case fields[0] == "method" && len(fields) == 2:
			if !slices.Contains(Methods, fields[1]) {
				return Policy{}, fmt.Errorf("%s: unknown method %q: use squash, merge or rebase", where, fields[1])
			}
			if method {
				return Policy{}, fmt.Errorf("%s: a second method line; name one method", where)
			}
			p.Method, method = fields[1], true
		default:
			return Policy{}, fmt.Errorf("%s: want `level <branch-glob> <fast|full|deep>`, `approve <branch-glob>` or `method squash|merge|rebase`, got %q", where, strings.TrimSpace(line))
		}
	}
	return p, nil
}

func validGlob(glob string) error {
	if _, err := path.Match(glob, ""); err != nil {
		return fmt.Errorf("bad branch glob %q: %w", glob, err)
	}
	return nil
}

func matches(glob, branch string) bool {
	ok, err := path.Match(glob, branch)
	return err == nil && ok
}

func (p Policy) Level(base, defaultBranch string) (proof.Level, string) {
	for _, r := range p.levels {
		if matches(r.glob, base) {
			return r.level, fmt.Sprintf("%s names %s for %s", MergeConfig, r.level, r.glob)
		}
	}
	if base == defaultBranch {
		return proof.Deep, "the default branch needs deep"
	}
	return proof.Full, "a branch other than the default needs full"
}

func (p Policy) ApprovalGlob(base string) (string, bool) {
	for _, glob := range p.approve {
		if matches(glob, base) {
			return glob, true
		}
	}
	return "", false
}

func ParseOwners(body string) []string {
	var owners []string
	for line := range strings.Lines(body) {
		if login := strings.TrimSpace(line); login != "" {
			owners = append(owners, strings.ToLower(login))
		}
	}
	return owners
}
