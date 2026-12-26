package stage

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

type answers map[string]string

func (a answers) run(_ context.Context, _ string, args ...string) (string, error) {
	for key, answer := range a {
		if strings.Contains(strings.Join(args, " "), key) {
			if strings.HasPrefix(answer, "error:") {
				return "", errors.New(strings.TrimPrefix(answer, "error:"))
			}
			return answer, nil
		}
	}
	return "", errors.New("unexpected gh " + strings.Join(args, " "))
}

func gh(a answers) *GitHub {
	return &GitHub{dir: ".", run: a.run}
}

var seven = Ref{Repo: "o/r", Number: 7}

func TestBlockedByIsSkippedQuietlyWhereTheHostHasNoDependencies(t *testing.T) {
	t.Parallel()
	g := gh(answers{"dependencies/blocked_by": "error:gh: Not Found (HTTP 404)"})
	refs, err := g.BlockedBy(context.Background(), seven)
	if err != nil || refs != nil {
		t.Fatalf("refs %v, err %v", refs, err)
	}
}

func TestBlockedByReportsAnyOtherFailure(t *testing.T) {
	t.Parallel()
	g := gh(answers{"dependencies/blocked_by": "error:gh: Server Error (HTTP 500)"})
	if _, err := g.BlockedBy(context.Background(), seven); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("err %v", err)
	}
}

func TestSubIssuesKeepTheirOwnRepository(t *testing.T) {
	t.Parallel()
	g := gh(answers{"issues/7/sub_issues": "https://api.github.com/repos/o/r\t8\nhttps://api.github.com/repos/X/Y\t3\n"})
	refs, err := g.SubIssues(context.Background(), seven)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Ref{{"o/r", 8}, {"x/y", 3}}; !slices.Equal(refs, want) {
		t.Fatalf("refs %v, want %v", refs, want)
	}
}

func TestPullRequestsReadTheirClosingReferences(t *testing.T) {
	t.Parallel()
	g := gh(answers{"pr list": `[{"number":9,"state":"OPEN","headRefName":"atlas/7-x","headRefOid":"abc","baseRefName":"main","url":"https://github.com/o/r/pull/9","body":"b","closingIssuesReferences":[{"url":"https://github.com/o/r/issues/7"},{"url":"https://github.com/x/y/issues/2"}]}]`})
	prs, err := g.PullRequests(context.Background(), seven)
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 1 || prs[0].State != "open" || prs[0].HeadSHA != "abc" || !slices.Equal(prs[0].Closes, []Ref{{"o/r", 7}, {"x/y", 2}}) {
		t.Fatalf("prs %+v", prs)
	}
}

func TestCommentsKeepMultiLineBodiesAndTheirTime(t *testing.T) {
	t.Parallel()
	g := gh(answers{"issues/7/comments": `{"author":"agent","body":"atlas:spec\nScope","url":"u1","created":"2026-01-02T03:04:05Z"}` + "\n"})
	comments, err := g.Comments(context.Background(), seven)
	if err != nil {
		t.Fatal(err)
	}
	want := Comment{Author: "agent", Body: "atlas:spec\nScope", URL: "u1", Created: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	if len(comments) != 1 || comments[0] != want {
		t.Fatalf("comments %+v", comments)
	}
}

func TestAPullRequestNumberIsNotAnIssue(t *testing.T) {
	t.Parallel()
	g := gh(answers{"repos/o/r/issues/7": `{"title":"t","state":"open","pull_request":{"url":"x"}}`})
	if _, err := g.Issue(context.Background(), seven); err == nil || !strings.Contains(err.Error(), "is a pull request") {
		t.Fatalf("err %v", err)
	}
}

func TestIssueReadsItsLabelsAndState(t *testing.T) {
	t.Parallel()
	g := gh(answers{"repos/o/r/issues/7": `{"title":"t","state":"OPEN","body":"b","html_url":"u","labels":[{"name":"bug"}]}`})
	issue, err := g.Issue(context.Background(), seven)
	if err != nil || issue.State != "open" || !slices.Equal(issue.Labels, []string{"bug"}) {
		t.Fatalf("issue %+v, err %v", issue, err)
	}
}

func TestAMissingFileIsNotFoundRatherThanAnError(t *testing.T) {
	t.Parallel()
	g := gh(answers{"contents/.atlas/owners": "error:gh: Not Found (HTTP 404)"})
	body, found, err := g.File(context.Background(), "o/r", ".atlas/owners")
	if err != nil || found || body != "" {
		t.Fatalf("body %q found %v err %v", body, found, err)
	}
}

func TestBranchesDropTheRefPrefix(t *testing.T) {
	t.Parallel()
	g := gh(answers{"matching-refs/heads/atlas/7-": "refs/heads/atlas/7-fix\tabc\n"})
	branches, err := g.Branches(context.Background(), "o/r", "atlas/7-")
	if err != nil || len(branches) != 1 || branches[0] != (Branch{Name: "atlas/7-fix", SHA: "abc"}) {
		t.Fatalf("branches %+v, err %v", branches, err)
	}
}

func TestQuestionedSearchesForTheAgentsQuestionComments(t *testing.T) {
	t.Parallel()
	g := gh(answers{`commenter:agent "atlas:question" in:comments`: "4\n12\n"})
	numbers, err := g.Questioned(context.Background(), "o/r", "agent")
	if err != nil || !slices.Equal(numbers, []int{4, 12}) {
		t.Fatalf("numbers %v, err %v", numbers, err)
	}
}

func TestParseRefAcceptsTheShortFormsAndTheURL(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]Ref{
		"#7":                               seven,
		"7":                                seven,
		"x/Y#3":                            {"x/y", 3},
		"https://github.com/x/y/issues/3":  {"x/y", 3},
		"https://github.com/x/y/issues/3/": {"x/y", 3},
	} {
		got, err := ParseRef(in, "o/r")
		if err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
}

func TestParseRefRefusesOtherForms(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"", "#0", "o/r", "https://github.com/o/r/pull/7", "#7x", "a/b/c#1"} {
		if _, err := ParseRef(in, "o/r"); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
	if _, err := ParseRef("#7", ""); err == nil || !strings.Contains(err.Error(), "names no repository") {
		t.Errorf("no current repository: err %v", err)
	}
}

func TestDependsOnReadsEveryReferenceOnItsLines(t *testing.T) {
	t.Parallel()
	body := "Intro mentions #99.\nDepends on #2 and x/y#3\n  depends on #2\nDependson #4\n"
	if got, want := DependsOn(body, "o/r"), []Ref{{"o/r", 2}, {"x/y", 3}}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
