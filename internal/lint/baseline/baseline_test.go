package baseline_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/lint/baseline"
	"github.com/squitoey/atlas/internal/lint/rule"
)

func finding(p, r string, line int) rule.Finding {
	return rule.Finding{Path: p, Line: line, Rule: r}
}

func TestWriteSortsOneLinePerPathAndRuleWithItsCount(t *testing.T) {
	dir := t.TempDir()
	err := baseline.Write(dir, []rule.Finding{
		finding("b.ts", "no-comments", 1),
		finding("a.ts", "strict-typescript", 2),
		finding("a.ts", "no-comments", 3),
		finding("a.ts", "no-comments", 9),
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dir, baseline.Path))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(body), "a.ts\tno-comments\t2\na.ts\tstrict-typescript\t1\nb.ts\tno-comments\t1\n"; got != want {
		t.Fatalf("baseline %q, want %q", got, want)
	}
	counts, ok, err := baseline.Read(dir)
	if err != nil || !ok || counts[baseline.Key{Path: "a.ts", Rule: "no-comments"}] != 2 || len(counts) != 3 {
		t.Fatalf("read back %v %v %v", counts, ok, err)
	}
}

func TestAMissingBaselineIsNotAnError(t *testing.T) {
	if counts, ok, err := baseline.Read(t.TempDir()); err != nil || ok || counts != nil {
		t.Fatalf("read %v %v %v, want nothing", counts, ok, err)
	}
}

func TestABrokenBaselineLineIsAnErrorNotIgnored(t *testing.T) {
	for _, body := range []string{"a.ts\tno-comments\n", "a.ts\tno-comments\tmany\n", "a.ts\tno-comments\t0\n"} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".atlas"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, baseline.Path), []byte("ok.ts\tno-comments\t1\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := baseline.Read(dir); err == nil || !strings.Contains(err.Error(), ":2:") {
			t.Errorf("%q: err %v, want one naming line 2", body, err)
		}
	}
}

func TestCompareFailsOnlyAPathAndRuleThatGrewOrIsNew(t *testing.T) {
	base := baseline.Counts{
		{Path: "a.ts", Rule: "no-comments"}:       2,
		{Path: "b.ts", Rule: "no-comments"}:       1,
		{Path: "c.ts", Rule: "strict-typescript"}: 3,
		{Path: "gone.ts", Rule: "no-comments"}:    1,
	}
	over, shrink := baseline.Compare(base, []rule.Finding{
		finding("a.ts", "no-comments", 1),
		finding("a.ts", "no-comments", 2),
		finding("b.ts", "no-comments", 1),
		finding("b.ts", "no-comments", 5),
		finding("c.ts", "strict-typescript", 4),
		finding("d.ts", "no-comments", 7),
		finding("a.ts", "strict-typescript", 8),
	})
	got := make([]string, 0, len(over))
	for _, f := range over {
		got = append(got, f.Path+":"+f.Rule)
	}
	if want := []string{"b.ts:no-comments", "b.ts:no-comments", "d.ts:no-comments", "a.ts:strict-typescript"}; !slices.Equal(got, want) {
		t.Fatalf("over %v, want %v", got, want)
	}
	want := []baseline.Shrink{
		{Key: baseline.Key{Path: "c.ts", Rule: "strict-typescript"}, From: 3, To: 1},
		{Key: baseline.Key{Path: "gone.ts", Rule: "no-comments"}, From: 1, To: 0},
	}
	if !slices.Equal(shrink, want) {
		t.Fatalf("shrink %v, want %v", shrink, want)
	}
}
