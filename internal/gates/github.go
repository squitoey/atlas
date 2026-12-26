package gates

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
)

type runner func(ctx context.Context, dir string, args ...string) (string, error)

type GitHub struct {
	dir  string
	run  runner
	repo string
}

func NewGitHub(dir string) *GitHub {
	return &GitHub{dir: dir, run: RunGH}
}

func RunGH(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("gh %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

type prJSON struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	State  string `json:"state"`
	Body   string `json:"body"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	HeadRefName string `json:"headRefName"`
	HeadRefOid  string `json:"headRefOid"`
	BaseRefName string `json:"baseRefName"`
	BaseRefOid  string `json:"baseRefOid"`
}

type repoJSON struct {
	NameWithOwner    string `json:"nameWithOwner"`
	DefaultBranchRef struct {
		Name string `json:"name"`
	} `json:"defaultBranchRef"`
}

func (g *GitHub) PullRequest(ctx context.Context, ref string) (PR, error) {
	raw, err := g.run(ctx, g.dir, "repo", "view", "--json", "nameWithOwner,defaultBranchRef")
	if err != nil {
		return PR{}, err
	}
	var repo repoJSON
	if err := json.Unmarshal([]byte(raw), &repo); err != nil {
		return PR{}, fmt.Errorf("reading gh repo view: %w", err)
	}
	raw, err = g.run(ctx, g.dir, "pr", "view", ref, "-R", repo.NameWithOwner, "--json", "number,url,state,body,author,headRefName,headRefOid,baseRefName,baseRefOid")
	if err != nil {
		return PR{}, err
	}
	var p prJSON
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return PR{}, fmt.Errorf("reading gh pr view: %w", err)
	}
	if owner := repoOfURL(p.URL); !strings.EqualFold(owner, repo.NameWithOwner) {
		return PR{}, fmt.Errorf("pull request %s is in %s, not in this repository's %s; run atlas merge in its own clone", ref, owner, repo.NameWithOwner)
	}
	g.repo = repo.NameWithOwner
	return PR{
		Number:        p.Number,
		URL:           p.URL,
		State:         p.State,
		Author:        p.Author.Login,
		Body:          p.Body,
		HeadRef:       p.HeadRefName,
		HeadSHA:       p.HeadRefOid,
		BaseRef:       p.BaseRefName,
		BaseSHA:       p.BaseRefOid,
		DefaultBranch: repo.DefaultBranchRef.Name,
	}, nil
}

func repoOfURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 4 || parts[2] != "pull" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

func (g *GitHub) api(ctx context.Context, path, jq string) ([][]string, error) {
	if g.repo == "" {
		return nil, fmt.Errorf("read the pull request before %s", path)
	}
	raw, err := g.run(ctx, g.dir, "api", "--paginate", "repos/"+g.repo+"/"+path, "--jq", jq)
	if err != nil {
		return nil, err
	}
	return tsv(raw), nil
}

func tsv(raw string) [][]string {
	var rows [][]string
	for line := range strings.Lines(raw) {
		if line = strings.TrimRight(line, "\r\n"); line != "" {
			rows = append(rows, strings.Split(line, "\t"))
		}
	}
	return rows
}

func (g *GitHub) Checks(ctx context.Context, sha string) ([]Check, error) {
	runs, err := g.api(ctx, "commits/"+sha+"/check-runs?per_page=100", `.check_runs[] | [.name, .status, (.conclusion // "")] | @tsv`)
	if err != nil {
		return nil, err
	}
	statuses, err := g.api(ctx, "commits/"+sha+"/status?per_page=100", `.statuses[] | [.context, .state] | @tsv`)
	if err != nil {
		return nil, err
	}
	return checksOf(runs, statuses), nil
}

func checksOf(runs, statuses [][]string) []Check {
	checks := make([]Check, 0, len(runs)+len(statuses))
	for _, r := range runs {
		r = append(r, "", "", "")
		state := r[2]
		if r[1] != "completed" {
			state = r[1]
		}
		checks = append(checks, Check{Name: r[0], State: state})
	}
	for _, s := range statuses {
		s = append(s, "", "")
		checks = append(checks, Check{Name: s[0], State: s[1]})
	}
	return checks
}

func (g *GitHub) Reviews(ctx context.Context, number int) ([]Review, error) {
	rows, err := g.api(ctx, "pulls/"+strconv.Itoa(number)+"/reviews?per_page=100", `.[] | [(.user.login // ""), .state, (.commit_id // "")] | @tsv`)
	if err != nil {
		return nil, err
	}
	reviews := make([]Review, 0, len(rows))
	for _, r := range rows {
		r = append(r, "", "", "")
		reviews = append(reviews, Review{Login: r[0], State: r[1], CommitID: r[2]})
	}
	return reviews, nil
}

func (g *GitHub) Viewer(ctx context.Context) (string, error) {
	out, err := g.run(ctx, g.dir, "api", "user", "--jq", ".login")
	return strings.TrimSpace(out), err
}

func (g *GitHub) Merge(ctx context.Context, number int, method, sha string) error {
	if g.repo == "" {
		return fmt.Errorf("read pull request #%d before merging it", number)
	}
	_, err := g.run(ctx, g.dir, "pr", "merge", strconv.Itoa(number), "-R", g.repo, "--"+method, "--match-head-commit", sha)
	return err
}
