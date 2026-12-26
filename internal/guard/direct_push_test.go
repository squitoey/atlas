package guard_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/squitoey/atlas/internal/guard"
)

func repository(t *testing.T, dir, list string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if list == "" {
		return dir
	}
	if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, guard.DirectPushList), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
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
	list := filepath.Join(l.log, guard.DirectPushList)
	want := guard.Decision{Deny: true, Rule: "no-merge", Reason: guard.NoPushMain.Reason + "; " + list + " does not list master"}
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
