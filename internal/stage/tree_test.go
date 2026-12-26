package stage_test

import (
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/stage"
)

func ref(repo string, n int) stage.Ref {
	return stage.Ref{Repo: repo, Number: n}
}

func (w *world) tree(root stage.Ref) stage.Tree {
	w.t.Helper()
	tree, err := w.stager().Tree(w.t.Context(), root)
	if err != nil {
		w.t.Fatal(err)
	}
	return tree
}

func summary(tree stage.Tree) string {
	lines := make([]string, 0, len(tree.Nodes))
	for _, n := range tree.Nodes {
		parts := []string{n.Issue.String(), n.Status}
		if n.Gate != "" {
			parts = append(parts, n.Gate)
		}
		for _, wait := range n.Waits {
			parts = append(parts, "waits:"+wait.String())
		}
		for _, s := range n.Stops {
			parts = append(parts, "stop:"+s.Kind)
		}
		lines = append(lines, strings.Join(parts, " "))
	}
	return strings.Join(lines, "\n")
}

func TestTheTreeOrdersDependenciesFirstAcrossRepositories(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	root, a, b, blocker, outside := ref(repo, 1), ref(repo, 2), ref(repo, 3), ref(repo, 5), ref("x/y", 4)
	w.addIssue(root, "Parent", "The idea")
	w.addIssue(a, "Slice A", "", "bug")
	w.addIssue(b, "Slice B", "Needs both.\nDepends on #2\ndepends on x/y#4, #2\n", "bug")
	w.addIssue(blocker, "Blocker", "", "bug")
	w.addIssue(outside, "Outside", "")
	w.close(outside)
	w.client.subs[root] = []stage.Ref{a, b}
	w.client.blockers[a] = []stage.Ref{blocker}
	got := summary(w.tree(root))
	want := strings.Join([]string{
		"o/r#5 ready red",
		"o/r#2 blocked waits:o/r#5",
		"x/y#4 done",
		"o/r#3 blocked waits:o/r#2",
		"o/r#1 blocked waits:o/r#2 waits:o/r#3",
	}, "\n")
	if got != want {
		t.Fatalf("tree:\n%s\nwant:\n%s", got, want)
	}
}

func TestANodeWhoseDependenciesAreClosedIsReady(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	root, dep := ref(repo, 1), ref(repo, 2)
	w.addIssue(root, "Root", "Depends on #2\n", "bug")
	w.addIssue(dep, "Dep", "")
	w.close(dep)
	if got := summary(w.tree(root)); got != "o/r#2 done\no/r#1 ready red" {
		t.Fatalf("tree:\n%s", got)
	}
}

func TestAnOpenQuestionBlocksANodeInTheTreeAndIsNamed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	root, dep := ref(repo, 1), ref(repo, 2)
	w.addIssue(root, "Root", "Depends on #2\n", "bug")
	w.addIssue(dep, "Dep", "", "bug")
	w.comment(dep, agent, stage.QuestionMarker+" which account?")
	w.comment(root, agent, stage.QuestionMarker+" which page?")
	tree := w.tree(root)
	if got := summary(tree); got != "o/r#2 blocked red stop:question\no/r#1 blocked waits:o/r#2 stop:question" {
		t.Fatalf("tree:\n%s", got)
	}
	text := tree.Text()
	if !strings.Contains(text, `2. blocked       o/r#1 "Root": waits on o/r#2`) || !strings.Contains(text, "stop 2026-01-01 question o/r#2 \"Dep\": which account? https://example.com/o/r#2/c1") {
		t.Fatalf("text:\n%s", text)
	}
}

func TestADependencyCycleIsAnErrorThatNamesIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a, b, c := ref(repo, 1), ref(repo, 2), ref("x/y", 3)
	w.addIssue(a, "A", "Depends on #2\n")
	w.addIssue(b, "B", "Depends on x/y#3\n")
	w.addIssue(c, "C", "Depends on o/r#2\n")
	_, err := w.stager().Tree(t.Context(), a)
	if err == nil || !strings.Contains(err.Error(), "dependency cycle o/r#2 -> x/y#3 -> o/r#2") {
		t.Fatalf("err %v", err)
	}
}

func TestADependencyNamedTwiceIsWalkedOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	root, dep := ref(repo, 1), ref(repo, 2)
	w.addIssue(root, "Root", "Depends on #2\nDepends on o/r#2\n", "bug")
	w.addIssue(dep, "Dep", "", "bug")
	w.client.subs[root] = []stage.Ref{dep}
	w.client.blockers[root] = []stage.Ref{dep, root}
	tree := w.tree(root)
	if got := summary(tree); got != "o/r#2 ready red\no/r#1 blocked waits:o/r#2" {
		t.Fatalf("tree:\n%s", got)
	}
	if deps := tree.Nodes[1].DependsOn; len(deps) != 1 || deps[0] != dep {
		t.Fatalf("depends on %v", deps)
	}
}

func TestQuestionsAcrossTheListedRepositoriesComeOldestFirst(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	here, there, answered := ref(repo, 1), ref("x/y", 4), ref(repo, 2)
	w.client.files[repo+":"+stage.ReposList] = "o/r\n\nx/y\n"
	w.client.files["x/y:.atlas/owners"] = owner + "\n"
	w.addIssue(here, "Here", "")
	w.addIssue(there, "There", "")
	w.addIssue(answered, "Answered", "")
	w.comment(there, agent, stage.QuestionMarker+" first?")
	w.comment(answered, agent, stage.QuestionMarker+" answered?")
	w.comment(here, agent, stage.QuestionMarker+" second?")
	w.comment(answered, owner, "yes")
	w.client.questioned = map[string][]int{repo: {1, 2}, "x/y": {4}}
	stops, err := w.stager().Questions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := stage.QuestionsText(stops)
	want := "2026-01-01 question x/y#4 \"There\": first? https://example.com/x/y#4/c1\n" +
		"2026-01-01 question o/r#1 \"Here\": second? https://example.com/o/r#1/c1\n"
	if got != want {
		t.Fatalf("questions:\n%s\nwant:\n%s", got, want)
	}
}

func TestWithoutAReposListOnlyThisRepositoryIsAsked(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	stops, err := w.stager().Questions(t.Context())
	if err != nil || len(stops) != 0 || stage.QuestionsText(stops) != "no open questions\n" {
		t.Fatalf("stops %v, err %v", stops, err)
	}
}

func TestABadReposLineIsRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.client.files[repo+":"+stage.ReposList] = "o/r\nnot a repo\n"
	if _, err := w.stager().Questions(t.Context()); err == nil || !strings.Contains(err.Error(), `line "not a repo" is not owner/repo`) {
		t.Fatalf("err %v", err)
	}
}
