package verdict_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/verdict"
)

func TestRecordAcceptedThenVerifyAcceptsThatTreeForTheItemAndForEveryItem(t *testing.T) {
	dir := repo(t)
	tree, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "diff matches the issue\n\nproof covers the change\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"issue-7", ""} {
		got, err := verdict.Verify(dir, "HEAD", item)
		if err != nil || got != tree {
			t.Fatalf("verify item %q: %q, %v; want %q, nil", item, got, err, tree)
		}
	}
	body, err := verdict.Show(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"atlas verdict v1\n", "tree " + tree + "\n", " result accepted\n", " by verifier\n", " reason 0001 diff matches the issue\n", " reason 0002 proof covers the change"} {
		if !strings.Contains(body, want) {
			t.Fatalf("note %q lacks %q", body, want)
		}
	}
}

func TestVerifyIgnoresAVerdictRecordedOnAnOlderTree(t *testing.T) {
	dir := repo(t)
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "ok\n")); err != nil {
		t.Fatal(err)
	}
	commit(t, dir, "change.txt")
	for _, item := range []string{"issue-7", ""} {
		if _, err := verdict.Verify(dir, "HEAD", item); !errors.Is(err, verdict.ErrNoVerdict) {
			t.Fatalf("verify item %q on a new tree: %v, want ErrNoVerdict", item, err)
		}
	}
	if _, err := verdict.Verify(dir, "HEAD^", "issue-7"); err != nil {
		t.Fatalf("verify the older tree itself: %v", err)
	}
}

func TestVerifyRefusesAnItemWithNoVerdictOnThisTreeEvenWhenAnotherItemIsAccepted(t *testing.T) {
	dir := repo(t)
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "ok\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := verdict.Verify(dir, "HEAD", "issue-8"); !errors.Is(err, verdict.ErrNoVerdict) {
		t.Fatalf("verify another item: %v, want ErrNoVerdict", err)
	}
}

func TestANewerRecordOnTheSameTreeReplacesTheOlderOneForThatItemOnly(t *testing.T) {
	dir := repo(t)
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "first look\n")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-8", verdict.Accepted), reasons(t, "other item\n")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "second look found a gap\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := verdict.Verify(dir, "HEAD", "issue-7"); !errors.Is(err, verdict.ErrRejected) {
		t.Fatalf("verify replaced item: %v, want ErrRejected", err)
	}
	if _, err := verdict.Verify(dir, "HEAD", "issue-8"); err != nil {
		t.Fatalf("verify untouched item: %v", err)
	}
	if _, err := verdict.Verify(dir, "HEAD", ""); !errors.Is(err, verdict.ErrRejected) {
		t.Fatalf("verify every item: %v, want ErrRejected", err)
	}
	body, err := verdict.Show(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "first look") || strings.Count(body, "issue-7") != 3 {
		t.Fatalf("note %q still holds the older record for issue-7", body)
	}

	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "gap closed\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := verdict.Verify(dir, "HEAD", ""); err != nil {
		t.Fatalf("verify after a newer accept: %v", err)
	}
}

func TestRecordRefusesADirtyTreeBecauseTheVerdictWouldNotMatchTheCommit(t *testing.T) {
	dir := repo(t)
	write(t, dir, "new.txt", "x\n")
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "ok\n")); !errors.Is(err, verdict.ErrDirty) {
		t.Fatalf("record: %v, want ErrDirty", err)
	}
	if _, err := verdict.Show(dir, "HEAD"); !errors.Is(err, verdict.ErrNoVerdict) {
		t.Fatalf("show: %v, want ErrNoVerdict", err)
	}
}

func TestRecordRefusesAReasonsFileWithNoReason(t *testing.T) {
	dir := repo(t)
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "\n  \n")); !errors.Is(err, verdict.ErrNoReasons) {
		t.Fatalf("record: %v, want ErrNoReasons", err)
	}
}

func TestRecordRefusesAnItemOrAgentNameThatIsNotOneWord(t *testing.T) {
	dir := repo(t)
	for name, e := range map[string]verdict.Entry{
		"item with a space": {Item: "issue 7", By: "verifier", Result: verdict.Accepted},
		"empty item":        {Item: "", By: "verifier", Result: verdict.Accepted},
		"agent with a tab":  {Item: "issue-7", By: "the\tverifier", Result: verdict.Accepted},
		"unknown result":    {Item: "issue-7", By: "verifier", Result: "maybe"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := verdict.Record(dir, "HEAD", e, reasons(t, "ok\n")); err == nil {
				t.Fatal("record: nil error, want a refusal")
			}
		})
	}
}

func TestVerifyAcceptsNoteLinesInAnyOrderAsASortedMergeLeavesThem(t *testing.T) {
	dir := handNote(t, "tree TREE\nitem issue-7 20261226T101010.000000001Z reason 0001 fine\natlas verdict v1\nitem issue-7 20261226T101010.000000001Z by verifier\nitem issue-7 20261226T101010.000000001Z result accepted\n")
	if _, err := verdict.Verify(dir, "HEAD", "issue-7"); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

func TestVerifyTakesTheLatestRecordWhenAMergeLeavesTwoForOneItem(t *testing.T) {
	older := "item issue-7 20261226T101010.000000001Z "
	newer := "item issue-7 20261226T111010.000000001Z "
	dir := handNote(t, "atlas verdict v1\ntree TREE\n"+
		newer+"result accepted\n"+newer+"by verifier\n"+newer+"reason 0001 fixed\n"+
		older+"result rejected\n"+older+"by verifier\n"+older+"reason 0001 broken\n")
	if _, err := verdict.Verify(dir, "HEAD", "issue-7"); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

func TestVerifyRefusesMalformedNotesSoNoVerdictCountsByAccident(t *testing.T) {
	s := "item issue-7 20261226T101010.000000001Z "
	good := s + "result accepted\n" + s + "by verifier\n" + s + "reason 0001 ok\n"
	for name, body := range map[string]string{
		"other tree":           "atlas verdict v1\ntree 0000000000000000000000000000000000000000\n" + good,
		"two trees":            "atlas verdict v1\ntree TREE\ntree 0000000000000000000000000000000000000000\n" + good,
		"no header":            "tree TREE\n" + good,
		"no tree":              "atlas verdict v1\n" + good,
		"unknown line":         "atlas verdict v1\ntree TREE\n" + good + "something else\n",
		"two results":          "atlas verdict v1\ntree TREE\n" + good + s + "result rejected\n",
		"no agent":             "atlas verdict v1\ntree TREE\n" + s + "result accepted\n" + s + "reason 0001 ok\n",
		"no reason":            "atlas verdict v1\ntree TREE\n" + s + "result accepted\n" + s + "by verifier\n",
		"bad stamp":            "atlas verdict v1\ntree TREE\nitem issue-7 yesterday result accepted\n",
		"unknown result":       "atlas verdict v1\ntree TREE\n" + s + "result maybe\n" + s + "by verifier\n" + s + "reason 0001 ok\n",
		"unnumbered reason":    "atlas verdict v1\ntree TREE\n" + s + "result accepted\n" + s + "by verifier\n" + s + "reason ok\n",
		"two texts one number": "atlas verdict v1\ntree TREE\n" + good + s + "reason 0001 other\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := handNote(t, body)
			if _, err := verdict.Verify(dir, "HEAD", "issue-7"); !errors.Is(err, verdict.ErrMalformed) {
				t.Fatalf("verify: %v, want ErrMalformed", err)
			}
		})
	}
}

func TestPushUnionsVerdictsThatTwoClonesRecordedOnTheSameTree(t *testing.T) {
	remote, a, b := clones(t)
	if _, _, err := verdict.Record(a, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "a checked it\n")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verdict.Record(b, "HEAD", entry("issue-8", verdict.Accepted), reasons(t, "b checked it\n")); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Push(a, "origin"); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Push(b, "origin"); err != nil {
		t.Fatal(err)
	}
	c := t.TempDir()
	git(t, c, "clone", "-q", remote, ".")
	identity(t, c)
	if err := verdict.Fetch(c, "origin"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"issue-7", "issue-8", ""} {
		if _, err := verdict.Verify(c, "HEAD", item); err != nil {
			t.Fatalf("verify item %q in a fresh clone: %v", item, err)
		}
	}
}

func TestPushKeepsTheLatestVerdictWhenTwoClonesJudgedTheSameItem(t *testing.T) {
	_, a, b := clones(t)
	if _, _, err := verdict.Record(a, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "a found a gap\n")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verdict.Record(b, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "b looked later\n")); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Push(a, "origin"); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Push(b, "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := verdict.Verify(b, "HEAD", "issue-7"); err != nil {
		t.Fatalf("verify after merging an older rejection: %v", err)
	}
}

func TestPushWithNoVerdictsOrRejectionsPushesNothingAndSucceeds(t *testing.T) {
	remote, a, _ := clones(t)
	if err := verdict.Push(a, "origin"); err != nil {
		t.Fatalf("push: %v", err)
	}
	if out := strings.TrimSpace(gitOut(t, a, "ls-remote", remote, "refs/notes/*")); out != "" {
		t.Fatalf("remote has notes %q after pushing none", out)
	}
}

func TestPushFailsWhenTheRemoteCannotBeReadInsteadOfPushingBlind(t *testing.T) {
	dir := repo(t)
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "ok\n")); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "remote", "add", "origin", filepath.Join(t.TempDir(), "missing"))
	if err := verdict.Push(dir, "origin"); err == nil {
		t.Fatal("push to an unreadable remote: nil error")
	}
}

func TestEachRejectedTreeCountsOnceAndTheSecondReachesTheStopCase(t *testing.T) {
	dir := repo(t)
	_, count, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "gap\n"))
	if err != nil || count != 1 {
		t.Fatalf("first rejection: count %d, %v; want 1", count, err)
	}
	_, count, err = verdict.Record(dir, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "same tree again\n"))
	if err != nil || count != 1 {
		t.Fatalf("same tree rejected again: count %d, %v; want 1", count, err)
	}
	if got, err := verdict.Rejections(dir, "issue-8"); err != nil || got != 0 {
		t.Fatalf("another item: %d, %v; want 0", got, err)
	}
	commit(t, dir, "second-try.txt")
	_, count, err = verdict.Record(dir, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "still broken\n"))
	if err != nil || count != verdict.StopAfter {
		t.Fatalf("second tree rejected: count %d, %v; want %d", count, err, verdict.StopAfter)
	}
	if got, err := verdict.Rejections(dir, "issue-7"); err != nil || got != 2 {
		t.Fatalf("rejections: %d, %v; want 2", got, err)
	}
}

func TestPushAndFetchCarryTheRejectionCountBetweenClones(t *testing.T) {
	_, a, b := clones(t)
	if _, _, err := verdict.Record(a, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "gap\n")); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Push(a, "origin"); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Fetch(b, "origin"); err != nil {
		t.Fatal(err)
	}
	if got, err := verdict.Rejections(b, "issue-7"); err != nil || got != 1 {
		t.Fatalf("rejections after fetch: %d, %v; want 1", got, err)
	}
	commit(t, b, "second-try.txt")
	if _, count, err := verdict.Record(b, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "still broken\n")); err != nil || count != 2 {
		t.Fatalf("second rejection in the other clone: count %d, %v; want 2", count, err)
	}
	if err := verdict.Push(b, "origin"); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Fetch(a, "origin"); err != nil {
		t.Fatal(err)
	}
	if got, err := verdict.Rejections(a, "issue-7"); err != nil || got != 2 {
		t.Fatalf("rejections back in the first clone: %d, %v; want 2", got, err)
	}
}

func TestFetchKeepsLocalVerdictsTheRemoteHasNotSeen(t *testing.T) {
	_, a, b := clones(t)
	if _, _, err := verdict.Record(a, "HEAD", entry("issue-7", verdict.Accepted), reasons(t, "pushed\n")); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Push(a, "origin"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verdict.Record(b, "HEAD", entry("issue-8", verdict.Accepted), reasons(t, "local only\n")); err != nil {
		t.Fatal(err)
	}
	if err := verdict.Fetch(b, "origin"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"issue-7", "issue-8"} {
		if _, err := verdict.Verify(b, "HEAD", item); err != nil {
			t.Fatalf("verify %s after fetch: %v", item, err)
		}
	}
}

func TestRejectionsRefusesAMalformedItemNote(t *testing.T) {
	dir := repo(t)
	if _, _, err := verdict.Record(dir, "HEAD", entry("issue-7", verdict.Rejected), reasons(t, "gap\n")); err != nil {
		t.Fatal(err)
	}
	object := strings.TrimSpace(gitOut(t, dir, "notes", "--ref="+verdict.ItemsRef, "list"))
	_, annotated, _ := strings.Cut(object, " ")
	git(t, dir, "notes", "--ref="+verdict.ItemsRef, "add", "-f", "-m", "atlas item issue-7\nsomething else\n", annotated)
	if _, err := verdict.Rejections(dir, "issue-7"); !errors.Is(err, verdict.ErrItemsMalformed) {
		t.Fatalf("rejections: %v, want ErrItemsMalformed", err)
	}
}

func entry(item string, result verdict.Result) verdict.Entry {
	return verdict.Entry{Item: item, By: "verifier", Result: result}
}

func reasons(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reasons")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func handNote(t *testing.T, body string) string {
	t.Helper()
	dir := repo(t)
	tree := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD^{tree}"))
	git(t, dir, "notes", "--ref="+verdict.Ref, "add", "-m", strings.ReplaceAll(body, "TREE", tree), tree)
	return dir
}

func clones(t *testing.T) (string, string, string) {
	t.Helper()
	remote := t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	a := repo(t)
	git(t, a, "remote", "add", "origin", remote)
	git(t, a, "push", "-q", "origin", "HEAD:refs/heads/main")
	b := t.TempDir()
	git(t, b, "clone", "-q", remote, ".")
	identity(t, b)
	return remote, a, b
}

func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	identity(t, dir)
	write(t, dir, "README", "x\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "init")
	return dir
}

func commit(t *testing.T, dir, name string) {
	t.Helper()
	write(t, dir, name, name+"\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", name)
}

func identity(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "test")
	git(t, dir, "config", "commit.gpgsign", "false")
	git(t, dir, "config", "core.hooksPath", "/dev/null")
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	gitOut(t, dir, args...)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = withoutRepositoryEnv(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func withoutRepositoryEnv(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	local := map[string]bool{}
	for _, name := range strings.Fields(string(out)) {
		local[name] = true
	}
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !local[name] {
			env = append(env, kv)
		}
	}
	return env
}
