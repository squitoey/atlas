package guard_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/guard"
)

func gitEnv(t *testing.T) []string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "--local-env-vars")
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	local := strings.Fields(string(out))
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !slices.Contains(local, name) && !strings.HasPrefix(name, "GIT_CONFIG") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=", "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=")
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeList(t *testing.T, dir, list string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, guard.DirectPushList), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
}

func commitList(t *testing.T, dir, list string) {
	t.Helper()
	writeList(t, dir, list)
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "list")
}

func repository(t *testing.T, dir, list string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	if list == "" {
		return dir
	}
	gitIn(t, dir, "init", "-q", "--bare", "-b", "main", dir+".origin")
	gitIn(t, dir, "remote", "add", "origin", dir+".origin")
	commitList(t, dir, list)
	gitIn(t, dir, "push", "-q", "origin", "main")
	gitIn(t, dir, "remote", "set-head", "origin", "main")
	return dir
}

func TestDirectPushIgnoresAListThatIsOnlyInTheWorkingTree(t *testing.T) {
	l := newLayout(t)
	writeList(t, l.other, "main\n")
	writeList(t, l.log, "main\nmaster\n")
	for _, dir := range []string{l.other, l.log} {
		if got := guard.Check(`git push origin master`, dir, production); !got.Deny {
			t.Errorf("%s: allowed, want refused", dir)
		}
	}
}

func TestDirectPushIgnoresAListCommittedLocallyButNotOnTheRemoteDefaultBranch(t *testing.T) {
	l := newLayout(t)
	commitList(t, l.log, "main\nmaster\n")
	if got := guard.Check(`git push origin master`, l.log, production); !got.Deny {
		t.Error("allowed a branch listed only in a local commit, want refused")
	}
	gitIn(t, l.log, "push", "-q", "origin", "main")
	if got := guard.Check(`git push origin master`, l.log, production); got.Deny {
		t.Errorf("denied with %q after the list reached the remote, want allowed", got.Reason)
	}
}

func TestDirectPushReadsTheBranchTheRemoteHeadNamesFirst(t *testing.T) {
	l := newLayout(t)
	gitIn(t, l.log, "checkout", "-q", "-b", "trunk")
	commitList(t, l.log, "master\n")
	gitIn(t, l.log, "push", "-q", "origin", "trunk")
	gitIn(t, l.log, "remote", "set-head", "origin", "trunk")
	if got := guard.Check(`git push origin master`, l.log, production); got.Deny {
		t.Errorf("origin/HEAD at trunk: denied with %q, want allowed", got.Reason)
	}
	gitIn(t, l.log, "remote", "set-head", "origin", "-d")
	if got := guard.Check(`git push origin master`, l.log, production); !got.Deny {
		t.Error("no origin/HEAD: allowed from trunk, want origin/main read and master refused")
	}
	if got := guard.Check(`git push origin main`, l.log, production); got.Deny {
		t.Errorf("no origin/HEAD: denied with %q, want origin/main read and main allowed", got.Reason)
	}
}

func TestDirectPushRefusesWhenTheRemoteDefaultBranchHasNoList(t *testing.T) {
	l := newLayout(t)
	gitIn(t, l.log, "rm", "-q", guard.DirectPushList)
	gitIn(t, l.log, "commit", "-q", "-m", "drop list")
	gitIn(t, l.log, "push", "-q", "origin", "main")
	writeList(t, l.log, "main\n")
	if got := guard.Check(`git push origin main`, l.log, production); got != guard.NoPushMain {
		t.Errorf("got %+v, want %+v", got, guard.NoPushMain)
	}
}

type layout struct {
	root, log, other, outside string
}

func newLayout(t *testing.T) layout {
	t.Helper()
	root := t.TempDir()
	l := layout{
		root:    root,
		log:     repository(t, filepath.Join(root, "log"), "\nmain\n\n"),
		other:   repository(t, filepath.Join(root, "other"), ""),
		outside: filepath.Join(root, "outside"),
	}
	if err := os.MkdirAll(filepath.Join(l.log, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.outside, 0o755); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestDirectPushAllowsABranchTheTargetRepositoryLists(t *testing.T) {
	l := newLayout(t)
	for _, tc := range []struct{ command, dir string }{
		{`git push origin main`, l.log},
		{`git push origin HEAD:main`, l.log},
		{`git push origin HEAD:refs/heads/main`, l.log},
		{`git push -u origin main`, l.log},
		{`git push origin main`, filepath.Join(l.log, "sub")},
		{`git -C ` + l.log + ` push origin main`, l.outside},
		{`git -C ../log push origin main`, l.outside},
		{`git -C ../log -C sub push origin main`, l.outside},
		{`cd ` + l.log + ` && git push origin main`, l.outside},
		{`cd ../log && git add . && git commit -m x && git push origin main`, l.outside},
		{`make && cd ../log && git push origin HEAD:main`, l.outside},
		{`bash -c 'git push origin main'`, l.log},
	} {
		if got := guard.Check(tc.command, tc.dir, production); got.Deny {
			t.Errorf("%q in %s: denied with %q, want allowed", tc.command, tc.dir, got.Reason)
		}
	}
}

func TestDirectPushRefusesABranchTheListLeavesOutAndNamesTheList(t *testing.T) {
	l := newLayout(t)
	want := guard.Decision{Deny: true, Rule: "no-merge", Reason: guard.NoPushMain.Reason + "; " + guard.DirectPushList + " on refs/remotes/origin/HEAD in " + l.log + " does not list master"}
	for _, command := range []string{
		`git push origin master`,
		`git push origin main master`,
		`git push origin HEAD:refs/heads/master`,
	} {
		if got := guard.Check(command, l.log, production); got != want {
			t.Errorf("%q: got %+v, want %+v", command, got, want)
		}
	}
}

func TestDirectPushIgnoresAListInADifferentRepository(t *testing.T) {
	l := newLayout(t)
	nested := repository(t, filepath.Join(l.log, "vendor", "lib"), "")
	for _, tc := range []struct{ command, dir string }{
		{`git push origin main`, l.other},
		{`git push origin main`, nested},
		{`git push origin main`, l.outside},
		{`git -C ` + l.other + ` push origin main`, l.log},
		{`cd ../other && git push origin main`, l.log},
		{`cd ` + l.log + ` && true; git push origin main`, l.other},
		{`git -C ` + l.log + ` status && git push origin main`, l.other},
	} {
		if got := guard.Check(tc.command, tc.dir, production); got != guard.NoPushMain {
			t.Errorf("%q in %s: got %+v, want %+v", tc.command, tc.dir, got, guard.NoPushMain)
		}
	}
}

func TestDirectPushStillRefusesAForcedOrDeletingPushToAListedBranch(t *testing.T) {
	l := newLayout(t)
	for _, command := range []string{
		`git push -f origin main`,
		`git push -uf origin main`,
		`git push --force origin main`,
		`git push --force-with-lease origin main`,
		`git push --force-with-lease=main origin main`,
		`git push origin +main`,
		`git push origin +HEAD:refs/heads/main`,
		`git push --delete origin main`,
		`git push -d origin main`,
		`git push origin :main`,
		`git push --mirror origin main`,
	} {
		if got := guard.Check(command, l.log, production); got != guard.NoPushMain {
			t.Errorf("%q: got %+v, want %+v", command, got, guard.NoPushMain)
		}
	}
}

func TestDirectPushRefusesWhenTheTargetDirectoryIsNotALiteral(t *testing.T) {
	l := newLayout(t)
	for _, tc := range []struct{ command, dir string }{
		{`git -C "$REPO" push origin main`, l.outside},
		{`git -C "$REPO" push origin main`, l.log},
		{`cd "$REPO" && git push origin main`, l.log},
		{`cd ~/log && git push origin main`, l.log},
		{`cd - && git push origin main`, l.log},
		{`cd ` + l.log + `; git push origin main`, l.outside},
		{`pushd ` + l.log + ` && git push origin main`, l.log},
		{`(cd ` + l.log + `) && git push origin main`, l.log},
		{`! cd ` + l.other + ` && git push origin main`, l.log},
		{`GIT_DIR=` + l.other + `/.git git push origin main`, l.log},
		{`env GIT_WORK_TREE=` + l.other + ` git push origin main`, l.log},
		{`git --git-dir=` + l.other + `/.git push origin main`, l.log},
		{`git --work-tree ` + l.other + ` push origin main`, l.log},
		{`git push origin main`, ""},
		{`git -C ../log push origin main`, ""},
	} {
		if got := guard.Check(tc.command, tc.dir, production); got != guard.NoPushMain {
			t.Errorf("%q in %q: got %+v, want %+v", tc.command, tc.dir, got, guard.NoPushMain)
		}
	}
}

func TestDirectPushLeavesTheOtherMergeChecksInPlace(t *testing.T) {
	l := newLayout(t)
	for _, command := range []string{
		`gh pr merge 3`,
		`gh api -X PUT repos/o/r/pulls/3/merge`,
		`git push origin main && gh pr merge 3`,
	} {
		if got := guard.Check(command, l.log, production); got != guard.NoMerge {
			t.Errorf("%q: got %+v, want %+v", command, got, guard.NoMerge)
		}
	}
}
