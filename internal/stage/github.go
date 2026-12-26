package stage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/squitoey/atlas/internal/gates"
)

type runner func(ctx context.Context, dir string, args ...string) (string, error)

type GitHub struct {
	*gates.GitHub
	dir string
	run runner
}

func NewGitHub(dir string) *GitHub {
	return &GitHub{GitHub: gates.NewGitHub(dir), dir: dir, run: gates.RunGH}
}

func notFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "HTTP 404")
}

func (g *GitHub) Repo(ctx context.Context) (string, error) {
	out, err := g.run(ctx, g.dir, "repo", "view", "--json", "nameWithOwner", "--jq", ".nameWithOwner")
	return strings.ToLower(strings.TrimSpace(out)), err
}

func issuePath(ref Ref) string {
	return "repos/" + ref.Repo + "/issues/" + strconv.Itoa(ref.Number)
}

type issueJSON struct {
	Title       string          `json:"title"`
	State       string          `json:"state"`
	Body        string          `json:"body"`
	URL         string          `json:"html_url"`
	PullRequest json.RawMessage `json:"pull_request"`
	Labels      []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

func (g *GitHub) Issue(ctx context.Context, ref Ref) (Issue, error) {
	raw, err := g.run(ctx, g.dir, "api", issuePath(ref))
	if err != nil {
		return Issue{}, err
	}
	var j issueJSON
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return Issue{}, fmt.Errorf("reading issue %s: %w", ref, err)
	}
	if len(j.PullRequest) > 0 && string(j.PullRequest) != "null" {
		return Issue{}, fmt.Errorf("%s is a pull request, not an issue; name the issue it works on", ref)
	}
	issue := Issue{Ref: ref, Title: j.Title, State: strings.ToLower(j.State), Body: j.Body, URL: j.URL}
	for _, l := range j.Labels {
		issue.Labels = append(issue.Labels, l.Name)
	}
	return issue, nil
}

type commentJSON struct {
	Author  string    `json:"author"`
	Body    string    `json:"body"`
	URL     string    `json:"url"`
	Created time.Time `json:"created"`
}

func (g *GitHub) Comments(ctx context.Context, ref Ref) ([]Comment, error) {
	raw, err := g.run(ctx, g.dir, "api", "--paginate", issuePath(ref)+"/comments?per_page=100",
		"--jq", `.[] | {author: (.user.login // ""), body: (.body // ""), url: .html_url, created: .created_at}`)
	if err != nil {
		return nil, err
	}
	var comments []Comment
	for line := range strings.Lines(raw) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var c commentJSON
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, fmt.Errorf("reading comments on %s: %w", ref, err)
		}
		comments = append(comments, Comment(c))
	}
	return comments, nil
}

func (g *GitHub) issueList(ctx context.Context, path string, quiet404 bool) ([]Ref, error) {
	raw, err := g.run(ctx, g.dir, "api", "--paginate", path+"?per_page=100", "--jq", `.[] | [.repository_url, .number] | @tsv`)
	if quiet404 && notFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var refs []Ref
	for line := range strings.Lines(raw) {
		repoURL, number, found := strings.Cut(strings.TrimSpace(line), "\t")
		if !found {
			continue
		}
		r, err := refOf(repoOfAPI(repoURL), number, "")
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		refs = append(refs, r)
	}
	return refs, nil
}

func repoOfAPI(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 3 || parts[len(parts)-3] != "repos" {
		return ""
	}
	return parts[len(parts)-2] + "/" + parts[len(parts)-1]
}

func (g *GitHub) SubIssues(ctx context.Context, ref Ref) ([]Ref, error) {
	return g.issueList(ctx, issuePath(ref)+"/sub_issues", false)
}

func (g *GitHub) BlockedBy(ctx context.Context, ref Ref) ([]Ref, error) {
	return g.issueList(ctx, issuePath(ref)+"/dependencies/blocked_by", true)
}

type pullJSON struct {
	Number      int    `json:"number"`
	State       string `json:"state"`
	HeadRefName string `json:"headRefName"`
	HeadRefOid  string `json:"headRefOid"`
	BaseRefName string `json:"baseRefName"`
	URL         string `json:"url"`
	Body        string `json:"body"`
	Closing     []struct {
		URL string `json:"url"`
	} `json:"closingIssuesReferences"`
}

func (g *GitHub) PullRequests(ctx context.Context, ref Ref) ([]PullRequest, error) {
	raw, err := g.run(ctx, g.dir, "pr", "list", "-R", ref.Repo, "--search", strconv.Itoa(ref.Number)+" in:body", "--state", "all", "--limit", "100",
		"--json", "number,state,headRefName,headRefOid,baseRefName,url,body,closingIssuesReferences")
	if err != nil {
		return nil, err
	}
	var list []pullJSON
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil, fmt.Errorf("reading pull requests for %s: %w", ref, err)
	}
	prs := make([]PullRequest, 0, len(list))
	for _, p := range list {
		pr := PullRequest{Number: p.Number, State: strings.ToLower(p.State), HeadRef: p.HeadRefName, HeadSHA: p.HeadRefOid, BaseRef: p.BaseRefName, URL: p.URL, Body: p.Body}
		for _, c := range p.Closing {
			if r, err := ParseRef(c.URL, ""); err == nil {
				pr.Closes = append(pr.Closes, r)
			}
		}
		prs = append(prs, pr)
	}
	return prs, nil
}

func (g *GitHub) Branches(ctx context.Context, repo, prefix string) ([]Branch, error) {
	raw, err := g.run(ctx, g.dir, "api", "--paginate", "repos/"+repo+"/git/matching-refs/heads/"+prefix, "--jq", `.[] | [.ref, .object.sha] | @tsv`)
	if err != nil {
		return nil, err
	}
	var branches []Branch
	for line := range strings.Lines(raw) {
		name, sha, found := strings.Cut(strings.TrimSpace(line), "\t")
		if found {
			branches = append(branches, Branch{Name: strings.TrimPrefix(name, "refs/heads/"), SHA: sha})
		}
	}
	return branches, nil
}

func (g *GitHub) File(ctx context.Context, repo, path string) (string, bool, error) {
	out, err := g.run(ctx, g.dir, "api", "-H", "Accept: application/vnd.github.raw+json", "repos/"+repo+"/contents/"+path)
	if notFound(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}

func (g *GitHub) Questioned(ctx context.Context, repo, login string) ([]int, error) {
	q := fmt.Sprintf(`repo:%s is:issue is:open commenter:%s %q in:comments`, repo, login, QuestionMarker)
	raw, err := g.run(ctx, g.dir, "api", "-X", "GET", "--paginate", "search/issues", "-f", "q="+q, "-f", "per_page=100", "--jq", ".items[].number")
	if err != nil {
		return nil, err
	}
	var numbers []int
	for _, f := range strings.Fields(raw) {
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, fmt.Errorf("reading the search for questions in %s: %w", repo, err)
		}
		numbers = append(numbers, n)
	}
	return numbers, nil
}
