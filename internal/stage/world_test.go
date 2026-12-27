package stage_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/squitoey/atlas/internal/gates"
	"github.com/squitoey/atlas/internal/proof"
	"github.com/squitoey/atlas/internal/stage"
	"github.com/squitoey/atlas/internal/verdict"
)

func TestMain(m *testing.M) {
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		panic(err)
	}
	for _, name := range strings.Fields(string(out)) {
		if err := os.Unsetenv(name); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

const (
	repo     = "o/r"
	agent    = "agent"
	owner    = "owner"
	stranger = "stranger"
	prNumber = 9
	branch   = "atlas/7-fix"
)

var (
	issue7 = stage.Ref{Repo: repo, Number: 7}
	epoch  = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
)

type fake struct {
	repo       string
	viewer     string
	issues     map[stage.Ref]stage.Issue
	comments   map[stage.Ref][]stage.Comment
	subs       map[stage.Ref][]stage.Ref
	blockers   map[stage.Ref][]stage.Ref
	prs        map[stage.Ref][]stage.PullRequest
	branches   map[string][]stage.Branch
	files      map[string]string
	questioned map[string][]int
	pulls      map[int]gates.PR
	checks     []gates.Check
	reviews    []gates.Review
}

func newFake() *fake {
	return &fake{
		repo: repo, viewer: agent,
		issues: map[stage.Ref]stage.Issue{}, comments: map[stage.Ref][]stage.Comment{},
		subs: map[stage.Ref][]stage.Ref{}, blockers: map[stage.Ref][]stage.Ref{},
		prs: map[stage.Ref][]stage.PullRequest{}, branches: map[string][]stage.Branch{},
		files:      map[string]string{repo + ":" + gates.OwnersList: owner + "\n" + agent + "\n"},
		questioned: map[string][]int{}, pulls: map[int]gates.PR{},
		checks: []gates.Check{{Name: "build", State: "success"}},
	}
}

func (f *fake) Repo(context.Context) (string, error)   { return f.repo, nil }
func (f *fake) Viewer(context.Context) (string, error) { return f.viewer, nil }
func (f *fake) Issue(_ context.Context, r stage.Ref) (stage.Issue, error) {
	issue, found := f.issues[r]
	if !found {
		return stage.Issue{}, os.ErrNotExist
	}
	return issue, nil
}

func (f *fake) Comments(_ context.Context, r stage.Ref) ([]stage.Comment, error) {
	return f.comments[r], nil
}

func (f *fake) SubIssues(_ context.Context, r stage.Ref) ([]stage.Ref, error) { return f.subs[r], nil }

func (f *fake) BlockedBy(_ context.Context, r stage.Ref) ([]stage.Ref, error) {
	return f.blockers[r], nil
}

func (f *fake) PullRequests(_ context.Context, r stage.Ref) ([]stage.PullRequest, error) {
	return f.prs[r], nil
}

func (f *fake) Branches(_ context.Context, repo, prefix string) ([]stage.Branch, error) {
	var out []stage.Branch
	for _, b := range f.branches[repo] {
		if strings.HasPrefix(b.Name, prefix) {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fake) File(_ context.Context, repo, path string) (string, bool, error) {
	body, found := f.files[repo+":"+path]
	return body, found, nil
}

func (f *fake) Questioned(_ context.Context, repo, _ string) ([]int, error) {
	return f.questioned[repo], nil
}

func (f *fake) PullRequest(_ context.Context, ref string) (gates.PR, error) {
	for _, pr := range f.pulls {
		if ref == pr.URL || ref == itoa(pr.Number) {
			return pr, nil
		}
	}
	return gates.PR{}, os.ErrNotExist
}

func (f *fake) Checks(context.Context, string) ([]gates.Check, error) { return f.checks, nil }
func (f *fake) Reviews(context.Context, int) ([]gates.Review, error)  { return f.reviews, nil }
func (f *fake) Merge(context.Context, int, string, string) error {
	return os.ErrPermission
}

type world struct {
	t      *testing.T
	root   string
	work   string
	eval   string
	base   string
	head   string
	client *fake
	clock  time.Time
}

var mainFiles = map[string]string{
	"README":           "x\n",
	".atlas/test":      "sh test.sh\n",
	".atlas/owners":    owner + "\n",
	".atlas/evidence":  "evidence\n",
	"test.sh":          "#!/bin/sh\ntrue\n",
	"evidence/old.txt": "x\n",
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	work := filepath.Join(root, "work")
	git(t, root, "init", "-q", "--bare", "-b", "main", origin)
	git(t, root, "clone", "-q", origin, work)
	identity(t, work)
	commitFiles(t, work, "main", mainFiles)
	git(t, work, "push", "-q", "origin", "HEAD:refs/heads/main")
	eval := filepath.Join(root, "eval")
	git(t, root, "clone", "-q", origin, eval)
	w := &world{t: t, root: root, work: work, eval: eval, base: revParse(t, work, "HEAD"), client: newFake(), clock: epoch}
	w.addIssue(issue7, "Fix the thing", "", "bug")
	return w
}

func (w *world) addIssue(ref stage.Ref, title, body string, labels ...string) {
	w.client.issues[ref] = stage.Issue{Ref: ref, Title: title, State: "open", Body: body, URL: "https://example.com/" + ref.Repo + "/issues/" + itoa(ref.Number), Labels: labels}
}

func (w *world) close(ref stage.Ref) {
	issue := w.client.issues[ref]
	issue.State = "closed"
	w.client.issues[ref] = issue
}

func (w *world) comment(ref stage.Ref, author, body string) {
	w.clock = w.clock.Add(time.Hour)
	n := len(w.client.comments[ref]) + 1
	w.client.comments[ref] = append(w.client.comments[ref], stage.Comment{Author: author, Body: body, URL: "https://example.com/" + ref.String() + "/c" + itoa(n), Created: w.clock})
}

func (w *world) push(files map[string]string) {
	w.t.Helper()
	commitFiles(w.t, w.work, "change", files)
	w.head = revParse(w.t, w.work, "HEAD")
	git(w.t, w.work, "push", "-q", "-f", "origin", "HEAD:refs/heads/"+branch, "HEAD:refs/pull/"+itoa(prNumber)+"/head")
	w.client.branches[repo] = []stage.Branch{{Name: branch, SHA: w.head}}
	if pr, open := w.client.pulls[prNumber]; open {
		pr.HeadSHA = w.head
		w.client.pulls[prNumber] = pr
		w.client.prs[issue7][0].HeadSHA = w.head
	}
}

func (w *world) fix() {
	w.push(map[string]string{"test.sh": "#!/bin/sh\ntest -f fixed\n", "fixed": "x\n"})
}

func (w *world) red() {
	w.t.Helper()
	if _, err := proof.Red(w.work, w.base, []string{"test.sh"}, io.Discard, io.Discard); err != nil {
		w.t.Fatal(err)
	}
	if err := proof.Push(w.work, "origin"); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) prove(level proof.Level) {
	w.t.Helper()
	if _, err := proof.RunLevel(w.work, level, io.Discard, io.Discard); err != nil {
		w.t.Fatal(err)
	}
	if err := proof.Push(w.work, "origin"); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) verdict(result verdict.Result) {
	w.t.Helper()
	reasons := filepath.Join(w.root, "reasons")
	if err := os.WriteFile(reasons, []byte("the diff does what the issue asks\nthe red test fails without the fix\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}
	if _, _, err := verdict.Record(w.work, "HEAD", verdict.Entry{Item: issue7.Item(), By: "verifier", Result: result}, reasons); err != nil {
		w.t.Fatal(err)
	}
	if err := verdict.Push(w.work, "origin"); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) openPR(headRef string) {
	const body = "Closes #7.\n"
	w.client.prs[issue7] = []stage.PullRequest{{Number: prNumber, State: "open", HeadRef: headRef, HeadSHA: w.head, BaseRef: "main", URL: prURL, Body: body, Closes: []stage.Ref{issue7}}}
	w.client.pulls[prNumber] = gates.PR{
		Number: prNumber, URL: prURL, State: "OPEN", Author: agent, Body: body,
		HeadRef: headRef, HeadSHA: w.head, BaseRef: "main", BaseSHA: w.base, DefaultBranch: "main",
	}
}

const prURL = "https://example.com/o/r/pull/9"

func (w *world) stager() *stage.Stager {
	w.t.Helper()
	s, err := stage.New(context.Background(), w.eval, w.client)
	if err != nil {
		w.t.Fatal(err)
	}
	return s
}

func (w *world) stage(ref stage.Ref) stage.Report {
	w.t.Helper()
	r, err := w.stager().Stage(context.Background(), ref)
	if err != nil {
		w.t.Fatal(err)
	}
	return r
}

func (w *world) want(ref stage.Ref, status, gate, skill, reason string) stage.Report {
	w.t.Helper()
	r := w.stage(ref)
	if r.Status != status || r.Gate != gate || r.Skill != skill || !strings.Contains(r.Reason, reason) {
		w.t.Fatalf("got status %q gate %q skill %q reason %q\nwant status %q gate %q skill %q reason containing %q", r.Status, r.Gate, r.Skill, r.Reason, status, gate, skill, reason)
	}
	return r
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func commitFiles(t *testing.T, dir, message string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", message)
}

func identity(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "test")
	git(t, dir, "config", "commit.gpgsign", "false")
}

func revParse(t *testing.T, dir, rev string) string {
	t.Helper()
	return strings.TrimSpace(git(t, dir, "rev-parse", rev))
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, stderr.String())
	}
	return string(out)
}
