package stage

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Ref struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
}

func (r Ref) String() string {
	return r.Repo + "#" + strconv.Itoa(r.Number)
}

func (r Ref) Item() string {
	return "issue-" + strconv.Itoa(r.Number)
}

const repoPattern = `[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`

var (
	shortRef   = regexp.MustCompile(`^(` + repoPattern + `)?#(\d+)$`)
	issueURL   = regexp.MustCompile(`^https?://[^/]+/(` + repoPattern + `)/issues/(\d+)/?$`)
	inlineRef  = regexp.MustCompile(`(?:\b(` + repoPattern + `))?#(\d+)\b`)
	dependsOn  = regexp.MustCompile(`(?i)^\s*depends on\b(.*)$`)
	closingRef = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s+(?:(` + repoPattern + `))?#(\d+)\b`)
)

func ParseRef(s, current string) (Ref, error) {
	s = strings.TrimSpace(s)
	if _, err := strconv.Atoi(s); err == nil {
		s = "#" + s
	}
	m := shortRef.FindStringSubmatch(s)
	if m == nil {
		m = issueURL.FindStringSubmatch(s)
	}
	if m == nil {
		return Ref{}, fmt.Errorf("issue %q: use #n, owner/repo#n or the issue's URL", s)
	}
	return refOf(m[1], m[2], current)
}

func refOf(repo, number, current string) (Ref, error) {
	if repo == "" {
		repo = current
	}
	if repo == "" {
		return Ref{}, fmt.Errorf("#%s names no repository, and this directory is in none", number)
	}
	n, err := strconv.Atoi(number)
	if err != nil || n <= 0 {
		return Ref{}, fmt.Errorf("issue number %q is not a positive number", number)
	}
	return Ref{Repo: strings.ToLower(repo), Number: n}, nil
}

func DependsOn(body, repo string) []Ref {
	var refs []Ref
	for line := range strings.Lines(body) {
		m := dependsOn.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if m == nil {
			continue
		}
		for _, found := range inlineRef.FindAllStringSubmatch(m[1], -1) {
			if r, err := refOf(found[1], found[2], repo); err == nil && !slices.Contains(refs, r) {
				refs = append(refs, r)
			}
		}
	}
	return refs
}

func closes(body string, issue Ref) bool {
	for _, m := range closingRef.FindAllStringSubmatch(body, -1) {
		if r, err := refOf(m[1], m[2], issue.Repo); err == nil && r == issue {
			return true
		}
	}
	return false
}
