package gates_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/gates"
	"github.com/squitoey/atlas/internal/proof"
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
	owner  = "owner"
	author = "agent"
)

type mergeCall struct {
	number int
	method string
	sha    string
}

type fake struct {
	pr      gates.PR
	checks  []gates.Check
	reviews []gates.Review
	viewer  string
	merges  []mergeCall
}

func (f *fake) PullRequest(context.Context, string) (gates.PR, error) { return f.pr, nil }
func (f *fake) Checks(context.Context, string) ([]gates.Check, error) { return f.checks, nil }
func (f *fake) Reviews(context.Context, int) ([]gates.Review, error)  { return f.reviews, nil }
func (f *fake) Viewer(context.Context) (string, error)                { return f.viewer, nil }
func (f *fake) Merge(_ context.Context, number int, method, sha string) error {
	f.merges = append(f.merges, mergeCall{number, method, sha})
	return nil
}

type setup struct {
	base      string
	head      string
	mainFiles map[string]string
	headFiles map[string]string
	level     proof.Level
	result    verdict.Result
}

type fixture struct {
	t      *testing.T
	eval   string
	work   string
	base   string
	client *fake
}

const migrations = "path db/*.sql\nversion ^V(\\d+)__\n"

func defaults() setup {
	return setup{base: "main", head: "topic", level: proof.Deep, result: verdict.Accepted}
}

func build(t *testing.T, s setup) *fixture {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	work := filepath.Join(root, "work")
	git(t, root, "init", "-q", "--bare", "-b", "main", origin)
	git(t, root, "clone", "-q", origin, work)
	identity(t, work)
	files := map[string]string{
		"README":          "x\n",
		".atlas/test":     "true\n",
		".atlas/owners":   owner + "\n",
		".atlas/evidence": "evidence\n",
	}
	for k, v := range s.mainFiles {
		files[k] = v
	}
	commitFiles(t, work, "main", files)
	git(t, work, "push", "-q", "origin", "HEAD:refs/heads/main")
	if s.base != "main" {
		git(t, work, "push", "-q", "origin", "HEAD:refs/heads/"+s.base)
	}
	base := revParse(t, work, "HEAD")
	head := map[string]string{"change.txt": "change\n"}
	if s.headFiles != nil {
		head = s.headFiles
	}
	commitFiles(t, work, "head", head)
	git(t, work, "push", "-q", "origin", "HEAD:refs/heads/"+s.head, "HEAD:refs/pull/7/head")
	if s.level != "" {
		if _, err := proof.RunLevel(work, s.level, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		if err := proof.Push(work, "origin"); err != nil {
			t.Fatal(err)
		}
	}
	if s.result != "" {
		reasons := filepath.Join(root, "reasons")
		if err := os.WriteFile(reasons, []byte("checked\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := verdict.Record(work, "HEAD", verdict.Entry{Item: "issue-7", By: "verifier", Result: s.result}, reasons); err != nil {
			t.Fatal(err)
		}
		if err := verdict.Push(work, "origin"); err != nil {
			t.Fatal(err)
		}
	}
	eval := filepath.Join(root, "eval")
	git(t, root, "clone", "-q", origin, eval)
	return &fixture{t: t, eval: eval, work: work, base: base, client: &fake{
		pr: gates.PR{
			Number: 7, URL: "https://example.com/o/r/pull/7", State: "OPEN", Author: author,
			Body: "Fixes the thing.\n", HeadRef: s.head, HeadSHA: revParse(t, work, "HEAD"),
			BaseRef: s.base, BaseSHA: base, DefaultBranch: "main",
		},
		checks: []gates.Check{{Name: "build", State: "success"}, {Name: "docs", State: "skipped"}},
		viewer: author,
	}}
}

func (f *fixture) approve(login, sha string) {
	f.client.reviews = append(f.client.reviews, gates.Review{Login: login, State: "APPROVED", CommitID: sha})
}

func (f *fixture) evaluate() map[string]gates.Result {
	f.t.Helper()
	results, err := gates.Evaluate(context.Background(), f.eval, f.client, f.client.pr)
	if err != nil {
		f.t.Fatal(err)
	}
	if len(results) != len(gates.Order) {
		f.t.Fatalf("got %d results, want %d", len(results), len(gates.Order))
	}
	byGate := map[string]gates.Result{}
	for i, r := range results {
		if r.Gate != gates.Order[i] {
			f.t.Fatalf("result %d is %s, want %s", i, r.Gate, gates.Order[i])
		}
		byGate[r.Gate] = r
	}
	return byGate
}

func (f *fixture) wantMissing(gate, reason string) {
	f.t.Helper()
	r := f.evaluate()[gate]
	if r.OK || !strings.Contains(r.Reason, reason) {
		f.t.Fatalf("%s: got %q, want missing with %q", gate, r, reason)
	}
}

func (f *fixture) wantOK(gate, reason string) {
	f.t.Helper()
	r := f.evaluate()[gate]
	if !r.OK || !strings.Contains(r.Reason, reason) {
		f.t.Fatalf("%s: got %q, want ok with %q", gate, r, reason)
	}
}

func (f *fixture) merge(dryRun bool) (gates.Outcome, string) {
	f.t.Helper()
	var out bytes.Buffer
	outcome, err := gates.Merge(context.Background(), f.eval, f.client, "7", dryRun, &out)
	if err != nil {
		f.t.Fatal(err)
	}
	return outcome, out.String()
}

func TestMergesWithTheHeadShaWhenEveryGateHolds(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	outcome, out := f.merge(false)
	if outcome != gates.Merged {
		t.Fatalf("outcome %v, output:\n%s", outcome, out)
	}
	want := []mergeCall{{7, "squash", f.client.pr.HeadSHA}}
	if len(f.client.merges) != 1 || f.client.merges[0] != want[0] {
		t.Fatalf("merges %+v, want %+v", f.client.merges, want)
	}
	for _, gate := range gates.Order {
		if !strings.Contains(out, "ok "+gate+": ") {
			t.Fatalf("output lacks an ok line for %s:\n%s", gate, out)
		}
	}
}

func TestMergesWithTheMethodTheDefaultBranchNames(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.mainFiles = map[string]string{gates.MergeConfig: "method rebase\n"}
	f := build(t, s)
	if outcome, out := f.merge(false); outcome != gates.Merged || f.client.merges[0].method != "rebase" {
		t.Fatalf("outcome %v, merges %+v, output:\n%s", outcome, f.client.merges, out)
	}
}

func TestDryRunNeverMergesEvenWhenEveryGateHolds(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	outcome, out := f.merge(true)
	if outcome != gates.WouldMerge || len(f.client.merges) != 0 || !strings.Contains(out, "dry run") {
		t.Fatalf("outcome %v, merges %+v, output:\n%s", outcome, f.client.merges, out)
	}
}

func TestAMissingGateMergesNothingAndNamesTheGate(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	f.client.checks = nil
	outcome, out := f.merge(false)
	if outcome != gates.Refused || len(f.client.merges) != 0 {
		t.Fatalf("outcome %v, merges %+v", outcome, f.client.merges)
	}
	if !strings.Contains(out, "missing ci: no check run or commit status") || !strings.Contains(out, "1 of 6 gates missing") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestRefusesCIWithNoCheckOnTheHead(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	f.client.checks = nil
	f.wantMissing(gates.CI, "no check run or commit status on")
}

func TestRefusesCIWithAFailedOrPendingCheck(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	f.client.checks = []gates.Check{{Name: "build", State: "success"}, {Name: "lint", State: "failure"}, {Name: "deploy", State: "in_progress"}}
	f.wantMissing(gates.CI, "lint is failure, deploy is in_progress")
}

func TestRefusesProofBelowDeepForTheDefaultBranch(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.level = proof.Full
	build(t, s).wantMissing(gates.Proof, "level deep or higher (the default branch needs deep)")
}

func TestRefusesATreeWithNoProof(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.level = ""
	build(t, s).wantMissing(gates.Proof, "no passing proof for this tree")
}

func TestAcceptsFullProofForABranchOtherThanTheDefault(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.base, s.head, s.level = "feature/cart", "slice", proof.Full
	build(t, s).wantOK(gates.Proof, "passed at full or higher (a branch other than the default needs full)")
}

func TestTheMergeFileSetsTheLevelAndTheFirstMatchWins(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.level = proof.Fast
	s.mainFiles = map[string]string{gates.MergeConfig: "level ma* fast\nlevel main deep\n"}
	build(t, s).wantOK(gates.Proof, "names fast for ma*")
}

func TestRefusesATreeWithNoVerdict(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.result = ""
	build(t, s).wantMissing(gates.Verdict, "no verdict for this tree")
}

func TestRefusesARejectedTree(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.result = verdict.Rejected
	build(t, s).wantMissing(gates.Verdict, "rejected")
}

func TestRefusesABodyWithAClaimOfBreadthAndNoCases(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	f.client.pr.Body = "This supports all products now.\n"
	f.wantMissing(gates.Claims, `body line 1: "supports all" is not followed by the cases checked`)
}

func TestAcceptsAClaimBackedByEvidenceAtTheHead(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.headFiles = map[string]string{"evidence/cards.png": "png\n"}
	f := build(t, s)
	f.client.pr.Body = "This supports all products:\n\n- cards: `evidence/cards.png`\n"
	f.wantOK(gates.Claims, "no claim of breadth in the pull request body lacks")
}

func migrationSetup(head map[string]string) setup {
	s := defaults()
	s.mainFiles = map[string]string{"db/V1__customers.sql": "CREATE TABLE customers (id INT);\n", ".atlas/migrations": migrations}
	s.headFiles = head
	return s
}

const newMigration = "db/V2__orders.sql"

func TestTheMigrationGateIsOffWithoutAMigrationsFile(t *testing.T) {
	t.Parallel()
	build(t, defaults()).wantOK(gates.Migration, "so the gate is off")
}

func TestAChangeWithoutAMigrationPassesTheMigrationGate(t *testing.T) {
	t.Parallel()
	build(t, migrationSetup(map[string]string{"src/app.go": "package app\n"})).wantOK(gates.Migration, "no migration in this change")
}

func TestRefusesAMigrationTheCheckRefuses(t *testing.T) {
	t.Parallel()
	f := build(t, migrationSetup(map[string]string{newMigration: "CREATE TABLE orders (id INT);\n", "src/app.go": "package app\n"}))
	f.wantMissing(gates.Migration, "atlas migration check refuses: src/app.go is neither a migration nor a migration test")
}

func TestRefusesAMigrationWithNoProsecution(t *testing.T) {
	t.Parallel()
	f := build(t, migrationSetup(map[string]string{newMigration: "CREATE TABLE orders (id INT);\n"}))
	f.wantMissing(gates.Migration, "no evidence/migration-prosecution.md at the head")
}

func TestRefusesAMigrationTheProsecutionFoundUnnecessary(t *testing.T) {
	t.Parallel()
	f := build(t, migrationSetup(map[string]string{newMigration: "CREATE TABLE orders (id INT);\n", "evidence/migration-prosecution.md": "# Case\n\nNOT NEEDED\n"}))
	f.wantMissing(gates.Migration, `ends with "NOT NEEDED", not NEEDED`)
}

func TestRefusesANeededMigrationWithoutAnOwnerApproval(t *testing.T) {
	t.Parallel()
	f := build(t, migrationSetup(map[string]string{newMigration: "CREATE TABLE orders (id INT);\n", "evidence/migration-prosecution.md": "# Case\n\nNEEDED\n\n"}))
	got := f.evaluate()
	if r := got[gates.Migration]; r.OK || !strings.Contains(r.Reason, "no owner approved the head") {
		t.Fatalf("migration: %q", r)
	}
	if r := got[gates.OwnerApproval]; r.OK || !strings.Contains(r.Reason, "required: the change has a migration") {
		t.Fatalf("owner-approval: %q", r)
	}
}

func TestAcceptsANeededMigrationTheOwnerApprovedAtTheHead(t *testing.T) {
	t.Parallel()
	f := build(t, migrationSetup(map[string]string{newMigration: "CREATE TABLE orders (id INT);\n", "evidence/migration-prosecution.md": "NEEDED\n"}))
	f.approve(owner, f.client.pr.HeadSHA)
	got := f.evaluate()
	if !got[gates.Migration].OK || !got[gates.OwnerApproval].OK {
		t.Fatalf("migration %q, owner-approval %q", got[gates.Migration], got[gates.OwnerApproval])
	}
}

func TestRefusesAHeadThatRemovesTheMigrationsFile(t *testing.T) {
	t.Parallel()
	s := migrationSetup(nil)
	f := build(t, s)
	git(t, f.work, "rm", "-q", ".atlas/migrations")
	git(t, f.work, "commit", "-qm", "drop gate")
	git(t, f.work, "push", "-q", "-f", "origin", "HEAD:refs/heads/topic", "HEAD:refs/pull/7/head")
	f.client.pr.HeadSHA = revParse(t, f.work, "HEAD")
	f.wantMissing(gates.Migration, "the head removes it")
}

func featureIntoMain() setup {
	s := defaults()
	s.head = "feature/cart"
	return s
}

func TestRefusesAFeatureBranchIntoTheDefaultBranchWithoutAnOwnerApproval(t *testing.T) {
	t.Parallel()
	build(t, featureIntoMain()).wantMissing(gates.OwnerApproval, "required: a feature branch merges into the default branch")
}

func TestAcceptsAFeatureBranchTheOwnerApprovedAtTheHead(t *testing.T) {
	t.Parallel()
	f := build(t, featureIntoMain())
	f.approve(owner, f.client.pr.HeadSHA)
	f.wantOK(gates.OwnerApproval, "owner approved")
}

func TestAnApprovalOfAnOlderCommitDoesNotCount(t *testing.T) {
	t.Parallel()
	f := build(t, featureIntoMain())
	f.approve(owner, f.base)
	f.wantMissing(gates.OwnerApproval, "owner approved "+f.base[:12]+", not the head")
}

func TestALaterChangeRequestReplacesAnApproval(t *testing.T) {
	t.Parallel()
	f := build(t, featureIntoMain())
	f.approve(owner, f.client.pr.HeadSHA)
	f.client.reviews = append(f.client.reviews, gates.Review{Login: owner, State: "CHANGES_REQUESTED", CommitID: f.client.pr.HeadSHA})
	f.wantMissing(gates.OwnerApproval, "owner's latest review is changes_requested")
}

func TestTheAuthorsOwnApprovalNeverCountsEvenWhenListedAsAnOwner(t *testing.T) {
	t.Parallel()
	s := featureIntoMain()
	s.mainFiles = map[string]string{".atlas/owners": owner + "\n" + author + "\n"}
	f := build(t, s)
	f.client.viewer = "someone-else"
	f.approve(author, f.client.pr.HeadSHA)
	f.wantMissing(gates.OwnerApproval, "agent wrote the pull request, and an author's own approval never counts")
}

func TestTheAccountRunningAtlasMergeNeverApproves(t *testing.T) {
	t.Parallel()
	s := featureIntoMain()
	s.mainFiles = map[string]string{".atlas/owners": owner + "\nrunner\n"}
	f := build(t, s)
	f.client.viewer = "runner"
	f.approve("runner", f.client.pr.HeadSHA)
	f.wantMissing(gates.OwnerApproval, "runner is the account running atlas merge")
}

func TestAnApprovalFromSomeoneNotListedDoesNotCount(t *testing.T) {
	t.Parallel()
	f := build(t, featureIntoMain())
	f.approve("stranger", f.client.pr.HeadSHA)
	f.wantMissing(gates.OwnerApproval, "no owner listed in .atlas/owners on origin/main approved")
}

func TestOwnersInTheWorkingTreeOnlyDoNotCount(t *testing.T) {
	t.Parallel()
	s := featureIntoMain()
	s.mainFiles = map[string]string{".atlas/owners": ""}
	f := build(t, s)
	write(t, f.eval, ".atlas/owners", "stranger\n")
	git(t, f.eval, "add", ".atlas/owners")
	identity(t, f.eval)
	git(t, f.eval, "commit", "-qm", "local owners")
	f.approve("stranger", f.client.pr.HeadSHA)
	f.wantMissing(gates.OwnerApproval, ".atlas/owners on origin/main lists no owner")
}

func TestOwnersAddedByTheHeadDoNotCount(t *testing.T) {
	t.Parallel()
	s := featureIntoMain()
	s.headFiles = map[string]string{".atlas/owners": owner + "\nstranger\n"}
	f := build(t, s)
	f.approve("stranger", f.client.pr.HeadSHA)
	f.wantMissing(gates.OwnerApproval, "no owner listed")
}

func TestTheMergeFileCanRequireApprovalForABase(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.mainFiles = map[string]string{gates.MergeConfig: "approve ma*\n"}
	build(t, s).wantMissing(gates.OwnerApproval, "required: .atlas/merge says approve ma*")
}

func TestAChangeToTheMergeRulesNeedsAnOwnerApprovalSoItCannotLowerItsOwnBar(t *testing.T) {
	t.Parallel()
	for _, file := range []string{gates.MergeConfig, gates.OwnersList, ".atlas/migrations"} {
		s := defaults()
		s.headFiles = map[string]string{file: "\n"}
		if file == ".atlas/migrations" {
			s.headFiles[file] = migrations
		}
		build(t, s).wantMissing(gates.OwnerApproval, "required: the change edits "+file)
	}
}

func TestApprovalIsNotRequiredForAnOrdinaryBranchIntoTheDefault(t *testing.T) {
	t.Parallel()
	build(t, defaults()).wantOK(gates.OwnerApproval, "not required for topic into main")
}

func TestRefusesToEvaluateAHeadThatMovedSinceItWasRead(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	f.client.pr.HeadSHA = f.base
	_, err := gates.Evaluate(context.Background(), f.eval, f.client, f.client.pr)
	if err == nil || !strings.Contains(err.Error(), "while atlas merge read it") {
		t.Fatalf("err %v, want the head-moved error", err)
	}
}

func TestRefusesAClosedPullRequest(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	f.client.pr.State = "MERGED"
	if _, err := gates.Evaluate(context.Background(), f.eval, f.client, f.client.pr); err == nil {
		t.Fatal("evaluated a merged pull request")
	}
}

func TestABrokenMergeFileFailsClosed(t *testing.T) {
	t.Parallel()
	s := defaults()
	s.mainFiles = map[string]string{gates.MergeConfig: "level main\n"}
	f := build(t, s)
	_, err := gates.Merge(context.Background(), f.eval, f.client, "7", false, io.Discard)
	if err == nil || len(f.client.merges) != 0 {
		t.Fatalf("err %v, merges %+v; want an error and no merge", err, f.client.merges)
	}
}

func TestEvaluateLeavesNoTemporaryWorktree(t *testing.T) {
	t.Parallel()
	f := build(t, defaults())
	f.evaluate()
	if out := git(t, f.eval, "worktree", "list", "--porcelain"); strings.Count(out, "worktree ") != 1 {
		t.Fatalf("worktrees left behind:\n%s", out)
	}
}

func commitFiles(t *testing.T, dir, message string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		write(t, dir, name, body)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", message)
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func identity(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "test")
	git(t, dir, "config", "commit.gpgsign", "false")
	git(t, dir, "config", "core.hooksPath", "/dev/null")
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
