package gates

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

type recorded struct {
	calls   [][]string
	answers map[string]string
}

func (r *recorded) run(_ context.Context, _ string, args ...string) (string, error) {
	r.calls = append(r.calls, args)
	key := strings.Join(args[:2], " ")
	if answer, found := r.answers[key]; found {
		return answer, nil
	}
	return "", errors.New("unexpected gh " + strings.Join(args, " "))
}

const repoView = `{"nameWithOwner":"o/r","defaultBranchRef":{"name":"main"}}`

func gitHub(answers map[string]string) (*GitHub, *recorded) {
	r := &recorded{answers: answers}
	return &GitHub{dir: ".", run: r.run}, r
}

func TestPullRequestReadsTheHeadBaseAndDefaultBranch(t *testing.T) {
	t.Parallel()
	g, _ := gitHub(map[string]string{
		"repo view": repoView,
		"pr view":   `{"number":12,"url":"https://github.com/o/r/pull/12","state":"OPEN","body":"b","author":{"login":"agent"},"headRefName":"topic","headRefOid":"aaa","baseRefName":"main","baseRefOid":"bbb"}`,
	})
	pr, err := g.PullRequest(context.Background(), "12")
	if err != nil {
		t.Fatal(err)
	}
	want := PR{Number: 12, URL: "https://github.com/o/r/pull/12", State: "OPEN", Author: "agent", Body: "b", HeadRef: "topic", HeadSHA: "aaa", BaseRef: "main", BaseSHA: "bbb", DefaultBranch: "main"}
	if pr != want {
		t.Fatalf("pr %+v, want %+v", pr, want)
	}
}

func TestPullRequestRefusesOneFromAnotherRepository(t *testing.T) {
	t.Parallel()
	g, _ := gitHub(map[string]string{
		"repo view": repoView,
		"pr view":   `{"number":12,"url":"https://github.com/other/r/pull/12","state":"OPEN"}`,
	})
	if _, err := g.PullRequest(context.Background(), "https://github.com/other/r/pull/12"); err == nil || !strings.Contains(err.Error(), "is in other/r, not in this repository's o/r") {
		t.Fatalf("err %v", err)
	}
}

func TestMergePassesTheHeadShaAndMethodToGh(t *testing.T) {
	t.Parallel()
	g, r := gitHub(map[string]string{"pr merge": ""})
	g.repo = "o/r"
	if err := g.Merge(context.Background(), 12, "squash", "abc"); err != nil {
		t.Fatal(err)
	}
	want := []string{"pr", "merge", "12", "-R", "o/r", "--squash", "--match-head-commit", "abc"}
	if len(r.calls) != 1 || !slices.Equal(r.calls[0], want) {
		t.Fatalf("calls %q, want %q", r.calls, want)
	}
}

func TestMergeRefusesBeforeThePullRequestWasRead(t *testing.T) {
	t.Parallel()
	g, r := gitHub(nil)
	if err := g.Merge(context.Background(), 12, "squash", "abc"); err == nil || len(r.calls) != 0 {
		t.Fatalf("err %v, calls %q", err, r.calls)
	}
}

func TestChecksJoinCheckRunsAndCommitStatuses(t *testing.T) {
	t.Parallel()
	got := checksOf(
		tsv("build\tcompleted\tsuccess\nlint\tin_progress\t\ndocs\tcompleted\tskipped\n"),
		tsv("ci/legacy\tpending\nci/other\tsuccess\n"),
	)
	want := []Check{{"build", "success"}, {"lint", "in_progress"}, {"docs", "skipped"}, {"ci/legacy", "pending"}, {"ci/other", "success"}}
	if !slices.Equal(got, want) {
		t.Fatalf("checks %+v, want %+v", got, want)
	}
}

func TestReviewsReadLoginStateAndCommit(t *testing.T) {
	t.Parallel()
	g, r := gitHub(map[string]string{"api --paginate": "owner\tAPPROVED\tabc\n\tCOMMENTED\t\n"})
	g.repo = "o/r"
	got, err := g.Reviews(context.Background(), 12)
	if err != nil {
		t.Fatal(err)
	}
	want := []Review{{"owner", "APPROVED", "abc"}, {"", "COMMENTED", ""}}
	if !slices.Equal(got, want) {
		t.Fatalf("reviews %+v, want %+v", got, want)
	}
	if r.calls[0][2] != "repos/o/r/pulls/12/reviews?per_page=100" {
		t.Fatalf("path %q", r.calls[0][2])
	}
}
