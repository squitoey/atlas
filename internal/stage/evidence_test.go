package stage_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/proof"
	"github.com/squitoey/atlas/internal/stage"
	"github.com/squitoey/atlas/internal/verdict"
)

func (w *world) evidence() stage.Evidence {
	w.t.Helper()
	ev, err := w.stager().PREvidence(w.t.Context(), "9")
	if err != nil {
		w.t.Fatal(err)
	}
	return ev
}

func TestPREvidenceListsTheProofVerdictMigrationFilesAndTheChangesEvidence(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.push(map[string]string{
		"test.sh":                           "#!/bin/sh\ntest -f fixed\n",
		"fixed":                             "x\n",
		"evidence/after.png":                "png\n",
		"evidence/run.log":                  "ok\n",
		"evidence/migration-census.md":      "census\n",
		"evidence/migration-prosecution.md": "NEEDED\n",
	})
	w.red()
	w.prove(proof.Fast)
	w.prove(proof.Full)
	w.verdict(verdict.Accepted)
	w.openPR(branch)
	ev := w.evidence()
	tree := revParse(t, w.work, "HEAD^{tree}")
	baseTree := revParse(t, w.work, w.base+"^{tree}")
	blob := "https://example.com/o/r/blob/" + w.head + "/"
	want := "## Evidence\n\n" +
		"Read from the notes at head `" + w.head[:12] + "` (tree `" + tree[:12] + "`) by `atlas stage --pr-evidence 9`.\n\n" +
		"- **Proof**: fast, full passed on this tree.\n" +
		"- **Red**: `test.sh` failed before the fix, on tree `" + baseTree[:12] + "`.\n" +
		"- **Verdict**: `issue-7` accepted by verifier.\n" +
		"  - the diff does what the issue asks\n" +
		"  - the red test fails without the fix\n" +
		"- **Migration census**: [evidence/migration-census.md](" + blob + "evidence/migration-census.md)\n" +
		"- **Migration prosecution**: [evidence/migration-prosecution.md](" + blob + "evidence/migration-prosecution.md)\n" +
		"- **Files** under `evidence/`:\n" +
		"  - evidence/after.png\n\n    ![evidence/after.png](" + blob + "evidence/after.png?raw=true)\n" +
		"  - [evidence/migration-census.md](" + blob + "evidence/migration-census.md)\n" +
		"  - [evidence/migration-prosecution.md](" + blob + "evidence/migration-prosecution.md)\n" +
		"  - [evidence/run.log](" + blob + "evidence/run.log)\n"
	if ev.Markdown != want {
		t.Fatalf("markdown:\n%s\nwant:\n%s", ev.Markdown, want)
	}
}

func TestPREvidenceSaysWhatIsMissingWhenNothingIsRecorded(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.fix()
	w.openPR(branch)
	ev := w.evidence()
	for _, line := range []string{
		"- **Proof**: none recorded on this tree.\n",
		"- **Verdict**: none recorded on this tree.\n",
		"- **Files**: this change adds nothing under `evidence/`.\n",
	} {
		if !strings.Contains(ev.Markdown, line) {
			t.Errorf("markdown lacks %q:\n%s", line, ev.Markdown)
		}
	}
	if strings.Contains(ev.Markdown, "Red") || strings.Contains(ev.Markdown, "Migration") {
		t.Errorf("markdown names evidence that does not exist:\n%s", ev.Markdown)
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"levels":[]`) || !strings.Contains(string(raw), `"files":[]`) || !strings.Contains(string(raw), `"verdicts":[]`) {
		t.Errorf("json %s", raw)
	}
}
