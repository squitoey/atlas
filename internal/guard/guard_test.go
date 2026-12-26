package guard_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/guard"
)

var production = []string{"db.prod.internal", "prod-cluster"}

func TestDeniesEachRuleWithItsReason(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    guard.Decision
	}{
		{`gh pr merge 12 --squash`, guard.NoMerge},
		{`gh pr merge --auto 12`, guard.NoMerge},
		{`gh api -X PUT repos/o/r/pulls/12/merge`, guard.NoMerge},
		{`git push origin main`, guard.NoPushMain},
		{`git push origin HEAD:main`, guard.NoPushMain},
		{`git push -f origin +feature:refs/heads/master`, guard.NoPushMain},
		{`git -C ../repo push origin main`, guard.NoPushMain},
		{`git stash`, guard.NoStash},
		{`git stash push -m wip`, guard.NoStash},
		{`git stash pop`, guard.NoStash},
		{`docker system prune -af`, guard.NoPrune},
		{`docker volume prune`, guard.NoPrune},
		{`rm -rf $DIR`, guard.GuardedRm},
		{`rm -rf "$DIR/build"`, guard.GuardedRm},
		{`rm -rf ${DIR}/build`, guard.GuardedRm},
		{`rm -f $(cat list)`, guard.GuardedRm},
		{"cat <<EOF > x.sh\necho hi\nEOF", guard.NoHeredoc},
		{"python3 - <<'PY'\nprint(1)\nPY", guard.NoHeredoc},
		{`ssh admin@db.prod.internal`, guard.NoProdTouch},
		{`kubectl --context PROD-CLUSTER get pods`, guard.NoProdTouch},
		{`make test && gh pr merge 3`, guard.NoMerge},
		{`echo $(git stash)`, guard.NoStash},
		{`sudo env X=1 rm -rf $X`, guard.GuardedRm},
		{`bash -c 'git stash'`, guard.NoStash},
		{`sh -c "$SCRIPT"`, guard.Unreadable},
		{`echo "unterminated`, guard.Unreadable},
	} {
		if got := guard.Check(tc.command, "", production); got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.command, got, tc.want)
		}
	}
}

func TestAllowsTheNearMissesBecauseTheGuardMustNotBlockOrdinaryWork(t *testing.T) {
	for _, command := range []string{
		`gh pr create --fill`,
		`gh pr view 12 --json state`,
		`gh api repos/o/r/pulls/12`,
		`git merge origin/main`,
		`git push -u origin feature/main-menu`,
		`git stash list`,
		`git stash show -p`,
		`docker rm my-container`,
		`docker compose down`,
		`rm -rf "${DIR:?}/build"`,
		`rm -rf "${DIR:?}"`,
		`rm -rf build/ ./tmp/*.log`,
		`cat <<<"$value"`,
		`ssh admin@staging.internal`,
		`go test ./...`,
		`bash -c 'go test ./...'`,
		``,
	} {
		if got := guard.Check(command, "", production); got.Deny {
			t.Errorf("%q: denied by %s, want allowed", command, got.Rule)
		}
	}
}

func TestAtlasMergeIsAllowedBecauseItIsTheOnlyRouteToMerge(t *testing.T) {
	for _, command := range []string{`atlas merge 12`, `atlas merge 12 --dry-run`, `go run ./cmd/atlas merge https://github.com/o/r/pull/12`} {
		if got := guard.Check(command, "", production); got.Deny {
			t.Errorf("%q: denied by %s, want allowed", command, got.Rule)
		}
	}
}

func TestTheGhMergeRefusalPointsToAtlasMerge(t *testing.T) {
	for _, command := range []string{`gh pr merge 12 --squash`, `gh api -X PUT repos/o/r/pulls/12/merge`} {
		got := guard.Check(command, "", production)
		if !got.Deny || got.Rule != "no-merge" || !strings.Contains(got.Reason, "use atlas merge") {
			t.Errorf("%q: got %+v, want a no-merge refusal that says use atlas merge", command, got)
		}
	}
}

func TestEveryRuleHasAnIDAndAReasonTheAgentCanAct(t *testing.T) {
	for _, d := range []guard.Decision{guard.Unreadable, guard.NoMerge, guard.NoPushMain, guard.NoStash, guard.NoPrune, guard.GuardedRm, guard.NoHeredoc, guard.NoProdTouch} {
		if !d.Deny || d.Rule == "" || d.Reason == "" {
			t.Errorf("decision %+v lacks a rule or reason", d)
		}
	}
}

func TestLoadProductionFindsTheListInAParentDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, guard.ProductionList), []byte("db.prod.internal\n\n prod-cluster \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := guard.LoadProduction(deep)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, production) {
		t.Fatalf("got %v, want %v", got, production)
	}
}

func TestLoadProductionWithNoListAllowsEverything(t *testing.T) {
	got, err := guard.LoadProduction(t.TempDir())
	if err != nil || got != nil {
		t.Fatalf("got %v, %v; want nil, nil", got, err)
	}
}
