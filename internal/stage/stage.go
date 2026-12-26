package stage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squitoey/atlas/internal/gates"
	"github.com/squitoey/atlas/internal/verdict"
)

const (
	SpecMarker     = "atlas:spec"
	QuestionMarker = "atlas:question"
	BugMarker      = "<!-- atlas:bug -->"
	BugLabel       = "bug"
	Approved       = "approved"
	ReposList      = ".atlas/repos"
)

const (
	Bug     = "bug"
	Feature = "feature"
)

const (
	Done         = "done"
	Ready        = "ready"
	Blocked      = "blocked"
	WaitingOwner = "waiting-owner"
)

const (
	GateSpec   = "spec"
	GateRed    = "red"
	GateBuild  = "build"
	GateProve  = "prove"
	GateReview = "review"
	GateShip   = "ship"
	GateMerge  = "merge"
	GateClone  = "clone"
)

const (
	SkillFeature = "feature"
	SkillTDD     = "tdd"
	SkillVerify  = "verify"
	SkillReview  = "simplify, then the verifier agent"
	SkillShip    = "ship"
	SkillMerge   = "atlas merge"
)

type Gate struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Skill  string `json:"skill,omitempty"`
	Reason string `json:"reason"`
	owner  bool
}

type Stop struct {
	Kind    string    `json:"kind"`
	Issue   Ref       `json:"issue"`
	Title   string    `json:"title,omitempty"`
	Text    string    `json:"text"`
	URL     string    `json:"url,omitempty"`
	Created time.Time `json:"created,omitzero"`
}

type Report struct {
	Issue     Ref    `json:"issue"`
	Title     string `json:"title"`
	URL       string `json:"url,omitempty"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Gate      string `json:"gate,omitempty"`
	Skill     string `json:"skill,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Head      string `json:"head,omitempty"`
	PR        int    `json:"pr,omitempty"`
	Gates     []Gate `json:"gates,omitempty"`
	Stops     []Stop `json:"stops,omitempty"`
	DependsOn []Ref  `json:"dependsOn,omitempty"`
	Waits     []Ref  `json:"waitsOn,omitempty"`
}

type Stager struct {
	dir     string
	client  Client
	repo    string
	agent   string
	owners  map[string][]string
	fetched bool
}

func New(ctx context.Context, dir string, client Client) (*Stager, error) {
	repo, err := client.Repo(ctx)
	if err != nil {
		return nil, err
	}
	agent, err := client.Viewer(ctx)
	if err != nil {
		return nil, err
	}
	if agent == "" {
		return nil, errors.New("the host names no account running atlas, so no comment can be told apart as the agent's")
	}
	return &Stager{dir: dir, client: client, repo: strings.ToLower(repo), agent: strings.ToLower(agent), owners: map[string][]string{}}, nil
}

func (s *Stager) Parse(arg string) (Ref, error) {
	return ParseRef(arg, s.repo)
}

func (s *Stager) ownersOf(ctx context.Context, repo string) ([]string, error) {
	if owners, found := s.owners[repo]; found {
		return owners, nil
	}
	body, _, err := s.client.File(ctx, repo, gates.OwnersList)
	if err != nil {
		return nil, err
	}
	var owners []string
	for _, o := range gates.ParseOwners(body) {
		if o != s.agent {
			owners = append(owners, o)
		}
	}
	s.owners[repo] = owners
	return owners, nil
}

func firstLine(body string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	return strings.TrimSpace(line)
}

func hasLine(body, want string) bool {
	for line := range strings.Lines(body) {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

func questionText(body string) string {
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), QuestionMarker))
	rest = strings.TrimSpace(strings.TrimPrefix(rest, ":"))
	if line := firstLine(rest); line != "" {
		return line
	}
	return "(no text after " + QuestionMarker + ")"
}

func (s *Stager) isAgent(login string) bool {
	return strings.EqualFold(login, s.agent)
}

func isOwner(owners []string, login string) bool {
	return slices.Contains(owners, strings.ToLower(login))
}

func (s *Stager) questions(issue Issue, comments []Comment, owners []string) (open []Stop, answered int) {
	for i, c := range comments {
		if !s.isAgent(c.Author) || !strings.HasPrefix(firstLine(c.Body), QuestionMarker) {
			continue
		}
		if slices.ContainsFunc(comments[i+1:], func(later Comment) bool { return isOwner(owners, later.Author) }) {
			answered++
			continue
		}
		open = append(open, Stop{Kind: "question", Issue: issue.Ref, Title: issue.Title, Text: questionText(c.Body), URL: c.URL, Created: c.Created})
	}
	return open, answered
}

func (s *Stager) spec(comments []Comment, owners []string) Gate {
	last := -1
	for i, c := range comments {
		if s.isAgent(c.Author) && firstLine(c.Body) == SpecMarker {
			last = i
		}
	}
	if last < 0 {
		return Gate{Name: GateSpec, Skill: SkillFeature, Reason: "no " + SpecMarker + " comment by " + s.agent + "; plan the feature and post the spec"}
	}
	for _, c := range comments[last+1:] {
		if isOwner(owners, c.Author) && hasLine(c.Body, Approved) {
			return Gate{Name: GateSpec, OK: true, Reason: "spec " + comments[last].URL + " approved by " + strings.ToLower(c.Author)}
		}
	}
	if len(owners) == 0 {
		return Gate{Name: GateSpec, Skill: SkillFeature, owner: true, Reason: gates.OwnersList + " on the default branch lists no owner other than " + s.agent + ", so no approval can count"}
	}
	return Gate{Name: GateSpec, Skill: SkillFeature, owner: true, Reason: "spec " + comments[last].URL + " waits for an owner's comment with the line " + Approved}
}

func kindOf(issue Issue) string {
	for _, l := range issue.Labels {
		if strings.EqualFold(l, BugLabel) {
			return Bug
		}
	}
	if strings.Contains(issue.Body, BugMarker) {
		return Bug
	}
	return Feature
}

func (s *Stager) Stage(ctx context.Context, ref Ref) (Report, error) {
	issue, err := s.client.Issue(ctx, ref)
	if err != nil {
		return Report{}, err
	}
	return s.stage(ctx, issue)
}

func (s *Stager) stage(ctx context.Context, issue Issue) (Report, error) {
	r := Report{Issue: issue.Ref, Title: issue.Title, URL: issue.URL, Kind: kindOf(issue)}
	if issue.State == "closed" {
		r.Status, r.Reason = Done, "the issue is closed"
		return r, nil
	}
	comments, err := s.client.Comments(ctx, issue.Ref)
	if err != nil {
		return Report{}, err
	}
	owners, err := s.ownersOf(ctx, issue.Ref.Repo)
	if err != nil {
		return Report{}, err
	}
	stops, answered := s.questions(issue, comments, owners)
	r.Stops = stops
	link, err := s.link(ctx, issue.Ref)
	if err != nil {
		return Report{}, err
	}
	if link.merged != nil && link.open == nil {
		r.Status, r.PR, r.Reason = Done, link.merged.Number, "pull request #"+strconv.Itoa(link.merged.Number)+" merged"
		return r, nil
	}
	if err := s.gates(ctx, &r, comments, owners, link); err != nil {
		return Report{}, err
	}
	if err := s.rejections(&r, answered); err != nil {
		return Report{}, err
	}
	r.Status = Ready
	last := r.Gates[len(r.Gates)-1]
	switch {
	case len(r.Stops) > 0:
		r.Status = Blocked
	case last.owner:
		r.Status = WaitingOwner
	}
	r.Gate, r.Skill, r.Reason = last.Name, last.Skill, last.Reason
	return r, nil
}

func (s *Stager) gates(ctx context.Context, r *Report, comments []Comment, owners []string, link link) error {
	if r.Kind == Feature {
		g := s.spec(comments, owners)
		r.Gates = append(r.Gates, g)
		if !g.OK {
			return nil
		}
	}
	if r.Issue.Repo != s.repo {
		r.Gates = append(r.Gates, Gate{Name: GateClone, Reason: "the head gates read the proof and verdict notes in a clone; run atlas stage " + r.Issue.String() + " in a clone of " + r.Issue.Repo})
		return nil
	}
	head, err := s.headOf(ctx, r, link)
	if err != nil {
		return err
	}
	r.Gates = append(r.Gates, head...)
	return nil
}

func (s *Stager) rejections(r *Report, answered int) error {
	if r.Issue.Repo != s.repo || answered > 0 || slices.ContainsFunc(r.Gates, func(g Gate) bool { return g.Name == GateReview && g.OK }) {
		return nil
	}
	count, err := verdict.Rejections(s.dir, r.Issue.Item())
	if err != nil {
		return err
	}
	if count >= verdict.StopAfter {
		r.Stops = append(r.Stops, Stop{Kind: "rejections", Issue: r.Issue, Title: r.Title, Text: fmt.Sprintf("%s was rejected on %d trees; attack the premise and ask the owner before another attempt", r.Issue.Item(), count)})
	}
	return nil
}

type link struct {
	open   *PullRequest
	merged *PullRequest
	branch *Branch
}

func (s *Stager) link(ctx context.Context, ref Ref) (link, error) {
	prs, err := s.client.PullRequests(ctx, ref)
	if err != nil {
		return link{}, err
	}
	var l link
	for i := range prs {
		pr := &prs[i]
		if !slices.Contains(pr.Closes, ref) && !closes(pr.Body, ref) {
			continue
		}
		switch pr.State {
		case "open":
			if l.open != nil {
				return link{}, fmt.Errorf("%s has two open pull requests, #%d and #%d; close one so the stage reads one head", ref, l.open.Number, pr.Number)
			}
			l.open = pr
		case "merged":
			l.merged = pr
		}
	}
	if l.open != nil {
		return l, nil
	}
	n := strconv.Itoa(ref.Number)
	var found []Branch
	for _, prefix := range []string{"atlas/" + n + "-", "feature/" + n} {
		branches, err := s.client.Branches(ctx, ref.Repo, prefix)
		if err != nil {
			return link{}, err
		}
		for _, b := range branches {
			if strings.HasPrefix(b.Name, "atlas/"+n+"-") || b.Name == "feature/"+n {
				found = append(found, b)
			}
		}
	}
	switch len(found) {
	case 0:
	case 1:
		l.branch = &found[0]
	default:
		names := make([]string, 0, len(found))
		for _, b := range found {
			names = append(names, b.Name)
		}
		return link{}, fmt.Errorf("%s has %d branches (%s); delete all but one so the stage reads one head", ref, len(found), strings.Join(names, ", "))
	}
	return l, nil
}
