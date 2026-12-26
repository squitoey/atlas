package stage

import (
	"context"
	"time"

	"github.com/squitoey/atlas/internal/gates"
)

type Issue struct {
	Ref    Ref
	Title  string
	State  string
	Body   string
	URL    string
	Labels []string
}

type Comment struct {
	Author  string
	Body    string
	URL     string
	Created time.Time
}

type PullRequest struct {
	Number  int
	State   string
	HeadRef string
	HeadSHA string
	BaseRef string
	URL     string
	Body    string
	Closes  []Ref
}

type Branch struct {
	Name string
	SHA  string
}

type Client interface {
	gates.Client
	Repo(ctx context.Context) (string, error)
	Issue(ctx context.Context, ref Ref) (Issue, error)
	Comments(ctx context.Context, ref Ref) ([]Comment, error)
	SubIssues(ctx context.Context, ref Ref) ([]Ref, error)
	BlockedBy(ctx context.Context, ref Ref) ([]Ref, error)
	PullRequests(ctx context.Context, ref Ref) ([]PullRequest, error)
	Branches(ctx context.Context, repo, prefix string) ([]Branch, error)
	File(ctx context.Context, repo, path string) (string, bool, error)
	Questioned(ctx context.Context, repo, login string) ([]int, error)
}
