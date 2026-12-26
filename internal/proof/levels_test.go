package proof_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/proof"
)

func noteOf(t *testing.T, dir string) string {
	t.Helper()
	tree := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD^{tree}"))
	return gitOut(t, dir, "notes", "--ref="+proof.Ref, "show", tree)
}

func TestVerifyStillAcceptsAVersionOneNoteAsAFastPassSoOldProofKeepsWorking(t *testing.T) {
	dir := repo(t, "true")
	tree := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD^{tree}"))
	git(t, dir, "notes", "--ref="+proof.Ref, "add", "-m", "atlas proof v1\ntree "+tree+"\nresult pass\ncommand true\n", tree)
	if _, err := proof.Verify(dir, "HEAD"); err != nil {
		t.Fatalf("verify fast: %v", err)
	}
	if _, err := proof.VerifyLevel(dir, "HEAD", proof.Full); !errors.Is(err, proof.ErrNoProof) {
		t.Fatalf("verify full on a v1 note: %v, want ErrNoProof", err)
	}
}

func TestRunLevelKeepsTheFastPassFromAVersionOneNote(t *testing.T) {
	dir := repo(t, "true")
	tree := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD^{tree}"))
	git(t, dir, "notes", "--ref="+proof.Ref, "add", "-m", "atlas proof v1\ntree "+tree+"\nresult pass\ncommand go test\n", tree)
	if _, err := proof.RunLevel(dir, proof.Full, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	want := "atlas proof v2\ntree " + tree + "\npass fast go test\npass full true\n"
	if got := noteOf(t, dir); got != want {
		t.Fatalf("note %q, want %q", got, want)
	}
}

func TestRunLevelRunsEachLevelsOwnCommandAndRecordsEveryPassOnOneNote(t *testing.T) {
	dir := repo(t, "fast exit 0\nfull test full = full\ndeep exit 3")
	for _, level := range []proof.Level{proof.Fast, proof.Full} {
		if _, err := proof.RunLevel(dir, level, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
			t.Fatalf("%s: %v", level, err)
		}
	}
	if _, err := proof.RunLevel(dir, proof.Deep, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, proof.ErrFailed) {
		t.Fatalf("deep: %v, want ErrFailed from its own failing command", err)
	}
	tree := strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD^{tree}"))
	want := "atlas proof v2\ntree " + tree + "\npass fast exit 0\npass full test full = full\n"
	if got := noteOf(t, dir); got != want {
		t.Fatalf("note %q, want %q", got, want)
	}
}

func TestOneCommandLineMeansTheSameCommandAtEveryLevel(t *testing.T) {
	dir := repo(t, "true")
	if _, err := proof.RunLevel(dir, proof.Deep, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(noteOf(t, dir), "\npass deep true\n") {
		t.Fatalf("note %q has no deep pass for the one command", noteOf(t, dir))
	}
}

func TestVerifyLevelAcceptsAPassAtThatLevelOrHigherOnly(t *testing.T) {
	dir := repo(t, "true")
	if _, err := proof.RunLevel(dir, proof.Full, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, level := range []proof.Level{proof.Fast, proof.Full} {
		if _, err := proof.VerifyLevel(dir, "HEAD", level); err != nil {
			t.Fatalf("verify %s after a full pass: %v", level, err)
		}
	}
	if _, err := proof.VerifyLevel(dir, "HEAD", proof.Deep); !errors.Is(err, proof.ErrNoProof) {
		t.Fatalf("verify deep after a full pass: %v, want ErrNoProof", err)
	}
	if _, err := proof.RunLevel(dir, proof.Deep, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := proof.VerifyLevel(dir, "HEAD", proof.Deep); err != nil {
		t.Fatalf("verify deep after a deep pass: %v", err)
	}
}

func TestTestCommandFileRefusesLevelFormsThatDoNotNameEveryLevel(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{"missing deep", "fast true\nfull true", "names no deep command"},
		{"missing full", "fast true\ndeep true", "names no full command"},
		{"one level line", "fast true", "names no full command"},
		{"unknown level", "fast true\nslow true\ndeep true", `line "slow true" does not start with fast, full or deep`},
		{"level twice", "fast true\nfast true\nfull true\ndeep true", "names the fast level twice"},
		{"level without command", "fast\nfull true\ndeep true", "the fast line has no command"},
		{"empty", "  \n", "is empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := repo(t, "true")
			write(t, dir, proof.TestCommand, tc.body+"\n")
			git(t, dir, "commit", "-qam", "levels")
			_, err := proof.RunLevel(dir, proof.Fast, &bytes.Buffer{}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("run: %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

func TestTestCommandFileAcceptsLevelsInAnyOrderWithBlankLines(t *testing.T) {
	dir := repo(t, "deep true\n\nfast true\nfull true")
	if _, err := proof.RunLevel(dir, proof.Fast, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

func TestParseLevelRefusesAnUnknownLevel(t *testing.T) {
	if _, err := proof.ParseLevel("slow"); err == nil {
		t.Fatal("ParseLevel(slow) passed")
	}
	if l, err := proof.ParseLevel("deep"); err != nil || l != proof.Deep {
		t.Fatalf("ParseLevel(deep) = %q, %v", l, err)
	}
}
