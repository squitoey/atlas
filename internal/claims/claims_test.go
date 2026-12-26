package claims_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/claims"
)

var firing = map[string]struct{ text, phrase string }{
	"supports-all":    {"The importer supports all printers.\n", "supports all"},
	"works-for-all":   {"This works for all sizes.\n", "works for all"},
	"works-for-every": {"It now works for every product we sell.\n", "works for every"},
	"every-noun":      {"The export covers every product.\n", "every product"},
	"all-noun-types":  {"Handles all product types.\n", "all product types"},
	"any-noun":        {"The editor handles any template.\n", "any template"},
	"everywhere":      {"The new button shows everywhere.\n", "everywhere"},
	"all-flows":       {"Fixes all flows at once.\n", "all flows"},
	"no-matter-which": {"Prices round the same no matter which channel.\n", "no matter which"},
	"in-every-case":   {"The order total is right in every case.\n", "in every case"},
}

func check(t *testing.T, text string, opt claims.Options) []claims.Finding {
	t.Helper()
	return claims.Check([]byte(text), opt)
}

func TestEveryBreadthPatternHasAFiringFixture(t *testing.T) {
	for _, p := range claims.Patterns {
		if _, ok := firing[p.ID]; !ok {
			t.Errorf("pattern %s has no firing fixture", p.ID)
		}
	}
	if len(firing) != len(claims.Patterns) {
		t.Errorf("%d fixtures for %d patterns", len(firing), len(claims.Patterns))
	}
}

func TestEachBreadthPatternFiresWhenNoCasesFollow(t *testing.T) {
	for _, p := range claims.Patterns {
		t.Run(p.ID, func(t *testing.T) {
			fx := firing[p.ID]
			got := check(t, "## Summary\n\n"+fx.text, claims.Options{})
			want := []claims.Finding{{Line: 3, Phrase: fx.phrase, Pattern: p.ID}}
			if len(got) != 1 || got[0] != want[0] {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestEachBreadthPatternPassesWhenFollowedByTheCasesCheckedWithEvidence(t *testing.T) {
	for _, p := range claims.Patterns {
		t.Run(p.ID, func(t *testing.T) {
			text := firing[p.ID].text + "\n- card: [run](https://example.com/runs/1)\n- poster: proofs/poster.png\n"
			if got := check(t, text, claims.Options{}); len(got) != 0 {
				t.Fatalf("got %+v, want none", got)
			}
		})
	}
}

var verbFixtures = map[string]string{
	"supports":   "The importer supported any template.\n",
	"works":      "Exports are working for any template.\n",
	"handles":    "The editor handles any template.\n",
	"covers":     "This test covers any template.\n",
	"renders":    "The preview renders any template.\n",
	"applies":    "The discount applies to any template.\n",
	"available":  "Gift wrap is available for any template.\n",
	"compatible": "The printer is compatible with any template.\n",
}

func TestEverySupportVerbHasAFixture(t *testing.T) {
	for _, v := range claims.SupportVerbs {
		if _, ok := verbFixtures[v.ID]; !ok {
			t.Errorf("support verb %s has no fixture", v.ID)
		}
	}
	if len(verbFixtures) != len(claims.SupportVerbs) {
		t.Errorf("%d fixtures for %d verbs", len(verbFixtures), len(claims.SupportVerbs))
	}
}

func TestEachSupportVerbMakesANounPatternAClaim(t *testing.T) {
	for _, v := range claims.SupportVerbs {
		t.Run(v.ID, func(t *testing.T) {
			got := check(t, verbFixtures[v.ID], claims.Options{})
			if len(got) != 1 || got[0].Pattern != "any-noun" {
				t.Fatalf("got %+v, want one any-noun finding", got)
			}
		})
	}
}

func TestNounPatternsWithoutASupportVerbInTheSentenceAreNotClaims(t *testing.T) {
	for _, text := range []string{
		"Reports any match it finds.\n",
		"A claim passes when every case carries evidence.\n",
		"Lists all product types in a table.\n",
		"It works. Then list any match below.\n",
	} {
		if got := check(t, text, claims.Options{}); len(got) != 0 {
			t.Errorf("%q: got %+v, want none", text, got)
		}
	}
}

func TestASupportVerbElsewhereInTheSameSentenceMakesItAClaim(t *testing.T) {
	got := check(t, "For any template, the preview renders correctly.\n", claims.Options{})
	if len(got) != 1 || got[0].Phrase != "any template" {
		t.Fatalf("got %+v", got)
	}
}

func TestWorksForEveryProductStillFires(t *testing.T) {
	got := check(t, "Checkout works for every product.\n", claims.Options{})
	if len(got) != 1 || got[0].Phrase != "works for every" {
		t.Fatalf("got %+v", got)
	}
}

func TestMatchingIgnoresCase(t *testing.T) {
	got := check(t, "SUPPORTS ALL printers\n", claims.Options{})
	if len(got) != 1 || got[0].Phrase != "SUPPORTS ALL" {
		t.Fatalf("got %+v", got)
	}
}

func TestAClaimWrappedAcrossLinesIsFoundOnTheLineItStarts(t *testing.T) {
	got := check(t, "First line.\nThe change works\nfor every size.\n", claims.Options{})
	if len(got) != 1 || got[0].Line != 2 || got[0].Phrase != "works for every" {
		t.Fatalf("got %+v", got)
	}
}

func TestOverlappingPatternsReportTheClaimOnce(t *testing.T) {
	got := check(t, "It supports all flows.\n", claims.Options{})
	if len(got) != 1 || got[0].Pattern != "supports-all" {
		t.Fatalf("got %+v", got)
	}
}

func TestListDirectlyUnderTheClaimInTheSameParagraphPasses(t *testing.T) {
	text := "Works for every size:\n- small [shot](evidence/small.png)\n- large https://example.com/large\n"
	if got := check(t, text, claims.Options{}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestTableOfCasesPassesWhenEveryDataRowHasEvidence(t *testing.T) {
	text := "Works for every size.\n\n| Size | Proof |\n|---|:---:|\n| small | [shot](a/small.png) |\n| large | `a/large.png` |\n"
	if got := check(t, text, claims.Options{}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestTableRowWithoutEvidenceFails(t *testing.T) {
	text := "Works for every size.\n\n| Size | Proof |\n|---|---|\n| small | [shot](a/small.png) |\n| large | looked fine |\n"
	if got := check(t, text, claims.Options{}); len(got) != 1 {
		t.Fatalf("got %+v, want one finding", got)
	}
}

func TestTableWithOnlyAHeaderListsNoCasesAndFails(t *testing.T) {
	text := "Works for every size.\n\n| Size | Proof |\n|---|---|\n"
	if got := check(t, text, claims.Options{}); len(got) != 1 {
		t.Fatalf("got %+v, want one finding", got)
	}
}

func TestOneCaseWithoutEvidenceFailsTheClaim(t *testing.T) {
	text := "Supports all printers:\n\n- laser [log](https://example.com/l)\n- inkjet, checked by hand\n"
	got := check(t, text, claims.Options{})
	if len(got) != 1 || got[0].Line != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestAParagraphBetweenTheClaimAndTheListFails(t *testing.T) {
	text := "Supports all printers.\n\nSome more words.\n\n- laser [log](https://example.com/l)\n"
	if got := check(t, text, claims.Options{}); len(got) != 1 {
		t.Fatalf("got %+v, want one finding", got)
	}
}

func TestAClaimInAListItemNeedsNestedCases(t *testing.T) {
	bare := "- supports all printers\n- laser [log](https://example.com/l)\n"
	if got := check(t, bare, claims.Options{}); len(got) != 1 {
		t.Fatalf("sibling items are not the cases checked: got %+v", got)
	}
	nested := "- supports all printers\n  - laser [log](https://example.com/l)\n  - inkjet `proofs/inkjet.txt`\n- next item\n"
	if got := check(t, nested, claims.Options{}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestEvidenceInAnItemsContinuationLineCounts(t *testing.T) {
	text := "Supports all printers:\n\n- laser, checked\n  at proofs/laser.log\n"
	if got := check(t, text, claims.Options{}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestAWordWithASlashIsNotAPath(t *testing.T) {
	text := "Supports all printers:\n\n- laser and/or inkjet\n"
	if got := check(t, text, claims.Options{}); len(got) != 1 {
		t.Fatalf("got %+v, want one finding", got)
	}
}

func TestClaimsInsideCodeFencesAreSkipped(t *testing.T) {
	text := "Intro.\n\n```text\nsupports all printers\n~~~\neverywhere\n```\n\n~~~~\nany template\n~~~~\nDone.\n"
	if got := check(t, text, claims.Options{}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestAClaimAfterAFenceClosesIsChecked(t *testing.T) {
	text := "```\ncode\n```\nIt works everywhere.\n"
	got := check(t, text, claims.Options{})
	if len(got) != 1 || got[0].Line != 4 {
		t.Fatalf("got %+v", got)
	}
}

func TestClaimsInsideInlineCodeAreSkipped(t *testing.T) {
	if got := check(t, "The rule refuses `supports all` and `any product`.\n", claims.Options{}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestTextWithoutClaimsIsClean(t *testing.T) {
	if got := check(t, "Fix the total on the order page.\n\nEverything else is unchanged.\n", claims.Options{}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func evidenceRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "proofs", "card"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "proofs", "card", "shot.png"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestEvidenceFolderAcceptsAnExistingFileInsideIt(t *testing.T) {
	opt := claims.Options{Root: evidenceRepo(t), EvidenceDir: "proofs"}
	for _, ref := range []string{"[shot](proofs/card/shot.png)", "`proofs/card/shot.png`", "./proofs/card/shot.png", "[shot](/proofs/card/shot.png#top)"} {
		text := "Works for every size:\n- card " + ref + "\n"
		if got := check(t, text, opt); len(got) != 0 {
			t.Errorf("%s: got %+v", ref, got)
		}
	}
}

func TestEvidenceFolderRefusesPathsOutsideItOrMissing(t *testing.T) {
	opt := claims.Options{Root: evidenceRepo(t), EvidenceDir: "proofs"}
	for _, ref := range []string{"[notes](notes.txt)", "`notes.txt/`", "proofs/card/missing.png", "[up](proofs/../notes.txt)", "[escape](../proofs/card/shot.png)", "`proofsx/card/shot.png`"} {
		text := "Works for every size:\n- card " + ref + "\n"
		if got := check(t, text, opt); len(got) != 1 {
			t.Errorf("%s: got %+v, want one finding", ref, got)
		}
	}
}

func TestEvidenceFolderStillAcceptsURLs(t *testing.T) {
	opt := claims.Options{Root: evidenceRepo(t), EvidenceDir: "proofs"}
	if got := check(t, "Works for every size:\n- card https://example.com/run/1\n", opt); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".atlas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, claims.EvidenceConfig), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLoadEvidenceDirReadsOnePath(t *testing.T) {
	dir, err := claims.LoadEvidenceDir(writeConfig(t, "\n./docs/proofs/\n\n"))
	if err != nil || dir != "docs/proofs" {
		t.Fatalf("got %q, %v", dir, err)
	}
}

func TestLoadEvidenceDirWithoutAConfigIsUnset(t *testing.T) {
	dir, err := claims.LoadEvidenceDir(t.TempDir())
	if err != nil || dir != "" {
		t.Fatalf("got %q, %v", dir, err)
	}
}

func TestLoadEvidenceDirRefusesMoreThanOnePathOrAPathOutsideTheRepository(t *testing.T) {
	for _, body := range []string{"a\nb\n", "/abs\n", "../up\n", ".\n"} {
		if _, err := claims.LoadEvidenceDir(writeConfig(t, body)); err == nil {
			t.Errorf("%q: no error", strings.TrimSpace(body))
		}
	}
}
