package stage

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Tree struct {
	Root  Ref      `json:"root"`
	Nodes []Report `json:"nodes"`
}

type node struct {
	issue Issue
	deps  []Ref
}

func (s *Stager) Tree(ctx context.Context, root Ref) (Tree, error) {
	nodes := map[Ref]*node{}
	queue := []Ref{root}
	for len(queue) > 0 {
		ref := queue[0]
		queue = queue[1:]
		if _, seen := nodes[ref]; seen {
			continue
		}
		n, err := s.node(ctx, ref)
		if err != nil {
			return Tree{}, err
		}
		nodes[ref] = n
		queue = append(queue, n.deps...)
	}
	order, err := topo(root, nodes)
	if err != nil {
		return Tree{}, err
	}
	tree := Tree{Root: root}
	status := map[Ref]string{}
	for _, ref := range order {
		n := nodes[ref]
		var waits []Ref
		for _, d := range n.deps {
			if status[d] != Done {
				waits = append(waits, d)
			}
		}
		var r Report
		if len(waits) == 0 || n.issue.State == "closed" {
			r, err = s.stage(ctx, n.issue)
		} else {
			r, err = s.waiting(ctx, n.issue, waits)
		}
		if err != nil {
			return Tree{}, err
		}
		r.DependsOn = n.deps
		status[ref] = r.Status
		tree.Nodes = append(tree.Nodes, r)
	}
	return tree, nil
}

func (s *Stager) node(ctx context.Context, ref Ref) (*node, error) {
	issue, err := s.client.Issue(ctx, ref)
	if err != nil {
		return nil, err
	}
	subs, err := s.client.SubIssues(ctx, ref)
	if err != nil {
		return nil, err
	}
	blockers, err := s.client.BlockedBy(ctx, ref)
	if err != nil {
		return nil, err
	}
	n := &node{issue: issue}
	for _, d := range slices.Concat(subs, blockers, DependsOn(issue.Body, ref.Repo)) {
		if d != ref && !slices.Contains(n.deps, d) {
			n.deps = append(n.deps, d)
		}
	}
	return n, nil
}

func (s *Stager) waiting(ctx context.Context, issue Issue, waits []Ref) (Report, error) {
	comments, err := s.client.Comments(ctx, issue.Ref)
	if err != nil {
		return Report{}, err
	}
	owners, err := s.ownersOf(ctx, issue.Ref.Repo)
	if err != nil {
		return Report{}, err
	}
	stops, _ := s.questions(issue, comments, owners)
	names := make([]string, 0, len(waits))
	for _, w := range waits {
		names = append(names, w.String())
	}
	return Report{
		Issue: issue.Ref, Title: issue.Title, URL: issue.URL, Kind: kindOf(issue), Status: Blocked,
		Reason: "waits on " + strings.Join(names, ", "), Stops: stops, Waits: waits,
	}, nil
}

func topo(root Ref, nodes map[Ref]*node) ([]Ref, error) {
	const (
		visiting = 1
		visited  = 2
	)
	state := map[Ref]int{}
	var order, path []Ref
	var visit func(Ref) error
	visit = func(r Ref) error {
		switch state[r] {
		case visited:
			return nil
		case visiting:
			cycle := append(slices.Clone(path[slices.Index(path, r):]), r)
			names := make([]string, 0, len(cycle))
			for _, c := range cycle {
				names = append(names, c.String())
			}
			return fmt.Errorf("dependency cycle %s: each waits on the next, so none can start; remove one link", strings.Join(names, " -> "))
		}
		state[r] = visiting
		path = append(path, r)
		for _, d := range nodes[r].deps {
			if err := visit(d); err != nil {
				return err
			}
		}
		path = path[:len(path)-1]
		state[r] = visited
		order = append(order, r)
		return nil
	}
	return order, visit(root)
}

var repoLine = regexp.MustCompile(`^` + repoPattern + `$`)

func (s *Stager) Questions(ctx context.Context) ([]Stop, error) {
	body, found, err := s.client.File(ctx, s.repo, ReposList)
	if err != nil {
		return nil, err
	}
	repos := []string{s.repo}
	if found {
		repos = nil
		for line := range strings.Lines(body) {
			repo := strings.ToLower(strings.TrimSpace(line))
			switch {
			case repo == "":
			case !repoLine.MatchString(repo):
				return nil, fmt.Errorf("%s: line %q is not owner/repo", ReposList, repo)
			case !slices.Contains(repos, repo):
				repos = append(repos, repo)
			}
		}
	}
	stops := []Stop{}
	for _, repo := range repos {
		numbers, err := s.client.Questioned(ctx, repo, s.agent)
		if err != nil {
			return nil, err
		}
		for _, n := range numbers {
			issue, err := s.client.Issue(ctx, Ref{Repo: repo, Number: n})
			if err != nil {
				return nil, err
			}
			if issue.State == "closed" {
				continue
			}
			comments, err := s.client.Comments(ctx, issue.Ref)
			if err != nil {
				return nil, err
			}
			owners, err := s.ownersOf(ctx, repo)
			if err != nil {
				return nil, err
			}
			open, _ := s.questions(issue, comments, owners)
			stops = append(stops, open...)
		}
	}
	slices.SortStableFunc(stops, func(a, b Stop) int { return a.Created.Compare(b.Created) })
	return stops, nil
}

func (s Stop) Line() string {
	when := ""
	if !s.Created.IsZero() {
		when = s.Created.UTC().Format("2006-01-02") + " "
	}
	return strings.TrimSpace(fmt.Sprintf("%s%s %s %s: %s %s", when, s.Kind, s.Issue, quoted(s.Title), s.Text, s.URL))
}

func quoted(title string) string {
	return strconv.Quote(title)
}

func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %s\n", r.Issue, r.Kind, quoted(r.Title))
	fmt.Fprintf(&b, "status %s\n", r.Status)
	if r.Gate != "" {
		fmt.Fprintf(&b, "next %s%s: %s\n", r.Gate, skillNote(r.Skill), r.Reason)
	} else if r.Reason != "" {
		fmt.Fprintf(&b, "%s\n", r.Reason)
	}
	for _, g := range r.Gates {
		word := "missing"
		if g.OK {
			word = "ok"
		}
		fmt.Fprintf(&b, "  %s %s: %s\n", word, g.Name, g.Reason)
	}
	for _, s := range r.Stops {
		fmt.Fprintf(&b, "stop %s\n", s.Line())
	}
	return b.String()
}

func skillNote(skill string) string {
	if skill == "" {
		return ""
	}
	return " (" + skill + ")"
}

func (t Tree) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s tree, dependencies first\n", t.Root)
	for i, r := range t.Nodes {
		line := fmt.Sprintf("%d. %-13s %s %s", i+1, r.Status, r.Issue, quoted(r.Title))
		switch {
		case r.Status == Done:
		case r.Gate != "":
			line += fmt.Sprintf(": %s%s: %s", r.Gate, skillNote(r.Skill), r.Reason)
		case r.Reason != "":
			line += ": " + r.Reason
		}
		fmt.Fprintln(&b, line)
		for _, s := range r.Stops {
			fmt.Fprintf(&b, "   stop %s\n", s.Line())
		}
	}
	return b.String()
}

func QuestionsText(stops []Stop) string {
	if len(stops) == 0 {
		return "no open questions\n"
	}
	var b strings.Builder
	for _, s := range stops {
		fmt.Fprintln(&b, s.Line())
	}
	return b.String()
}
