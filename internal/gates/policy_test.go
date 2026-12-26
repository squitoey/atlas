package gates_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/gates"
	"github.com/squitoey/atlas/internal/proof"
)

func TestPolicyRefusesBadLines(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ body, want string }{
		{"level main\n", "want `level <branch-glob> <fast|full|deep>`"},
		{"level main fastest\n", `unknown level "fastest"`},
		{"level [ deep\n", "bad branch glob"},
		{"approve\n", "want `level"},
		{"method octopus\n", `unknown method "octopus"`},
		{"method squash\nmethod rebase\n", "a second method line"},
		{"merge everything\n", "want `level"},
	} {
		_, err := gates.ParsePolicy(tc.body)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err %v, want %q", tc.body, err, tc.want)
		}
	}
}

func TestPolicyDefaultsToSquashAndDeepForTheDefaultBranch(t *testing.T) {
	t.Parallel()
	p, err := gates.ParsePolicy("\n")
	if err != nil {
		t.Fatal(err)
	}
	if p.Method != "squash" {
		t.Fatalf("method %q, want squash", p.Method)
	}
	for _, tc := range []struct {
		base string
		want proof.Level
	}{{"main", proof.Deep}, {"feature/cart", proof.Full}, {"release", proof.Full}} {
		if got, _ := p.Level(tc.base, "main"); got != tc.want {
			t.Errorf("base %s: level %s, want %s", tc.base, got, tc.want)
		}
	}
	if _, found := p.ApprovalGlob("main"); found {
		t.Fatal("no approve line, yet approval is required")
	}
}

func TestPolicyGlobsMatchOneBranchSegment(t *testing.T) {
	t.Parallel()
	p, err := gates.ParsePolicy("level feature/* deep\napprove release/*\nmethod merge\n")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := p.Level("feature/cart", "main"); got != proof.Deep {
		t.Fatalf("feature/cart: %s, want deep", got)
	}
	if got, _ := p.Level("feature/cart/slice", "main"); got != proof.Full {
		t.Fatalf("feature/cart/slice: %s, want full", got)
	}
	if _, found := p.ApprovalGlob("release/1"); !found {
		t.Fatal("release/1 needs approval")
	}
	if p.Method != "merge" {
		t.Fatalf("method %q", p.Method)
	}
}

func TestOwnersAreOneLoginPerLineIgnoringCase(t *testing.T) {
	t.Parallel()
	if got := gates.ParseOwners("Owner\n\n  second \n"); !slices.Equal(got, []string{"owner", "second"}) {
		t.Fatalf("owners %q", got)
	}
}
