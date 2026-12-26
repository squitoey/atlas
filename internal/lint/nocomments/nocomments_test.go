package nocomments_test

import (
	"os"
	"slices"
	"testing"

	"github.com/squitoey/atlas/internal/lint/nocomments"
	"github.com/squitoey/atlas/internal/lint/rule"
)

func check(t *testing.T, name string) []int {
	t.Helper()
	src, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	findings := (nocomments.Rule{}).Check(rule.File{Path: name, Src: src})
	lines := make([]int, 0, len(findings))
	for _, f := range findings {
		if f.Rule != nocomments.ID || f.Message != nocomments.Message {
			t.Fatalf("finding %+v, want rule %q with its message", f, nocomments.ID)
		}
		lines = append(lines, f.Line)
	}
	return lines
}

func TestRefusesEveryKindOfCommentBecauseCommentsDriftFromTheCode(t *testing.T) {
	if got, want := check(t, "refused.go"), []int{1, 4, 7, 11, 16}; !slices.Equal(got, want) {
		t.Fatalf("findings on lines %v, want %v", got, want)
	}
}

func TestAllowsDirectivesGeneratedHeadersAndLicenseHeadersBecauseToolsAndLawRequireThem(t *testing.T) {
	if got := check(t, "allowed.go"); len(got) != 0 {
		t.Fatalf("findings on lines %v, want none", got)
	}
}

func TestAllowsTheWholeHeaderOfAGeneratedFileBecauseTheGeneratorWritesIt(t *testing.T) {
	if got := check(t, "generated.go"); len(got) != 0 {
		t.Fatalf("findings on lines %v, want none", got)
	}
}

func TestRefusesACommentBelowTheHeaderOfAGeneratedFileSoTheHeaderIsNoEscapeHatch(t *testing.T) {
	if got, want := check(t, "generated_body.go"), []int{6}; !slices.Equal(got, want) {
		t.Fatalf("findings on lines %v, want %v", got, want)
	}
}

func TestReportsAFileThatDoesNotParseRatherThanPassingIt(t *testing.T) {
	findings := (nocomments.Rule{}).Check(rule.File{Path: "broken.go", Src: []byte("package\n")})
	if len(findings) != 1 || findings[0].Rule != nocomments.ID {
		t.Fatalf("findings %+v, want one %q finding", findings, nocomments.ID)
	}
}

func TestIgnoresFilesThatAreNotGo(t *testing.T) {
	if findings := (nocomments.Rule{}).Check(rule.File{Path: "notes.txt", Src: []byte("// hi\n")}); len(findings) != 0 {
		t.Fatalf("findings %+v, want none", findings)
	}
}
