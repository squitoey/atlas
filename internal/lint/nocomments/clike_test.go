package nocomments_test

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/squitoey/atlas/internal/lint/nocomments"
	"github.com/squitoey/atlas/internal/lint/rule"
)

func findings(t *testing.T, name string) []string {
	t.Helper()
	src, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return lines(nocomments.Rule{}.Check(rule.File{Path: name, Src: src}))
}

func lines(found []rule.Finding) []string {
	out := make([]string, 0, len(found))
	for _, f := range found {
		kind := "comment"
		switch f.Message {
		case nocomments.TSIgnoreMessage:
			kind = "ts-ignore"
		case nocomments.DeprecationReasonMessage:
			kind = "deprecation-reason"
		}
		out = append(out, strconv.Itoa(f.Line)+":"+f.Rule+":"+kind)
	}
	return out
}

func TestRefusesTypeScriptCommentsButNotSlashesInStringsTemplatesOrRegexes(t *testing.T) {
	want := []string{
		"3:no-comments:comment",
		"4:no-comments:comment",
		"6:no-comments:comment",
		"9:no-comments:comment",
		"17:no-comments:deprecation-reason",
		"20:no-comments:ts-ignore",
		"21:no-comments:comment",
	}
	if got := findings(t, "refused.ts"); !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestAllowsTypeScriptToolDirectivesLicenseHeadersAndDeprecationsBecauseToolsNeedThem(t *testing.T) {
	if got := findings(t, "allowed.ts"); len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestRefusesJavaCommentsButNotSlashesInStringsCharsOrTextBlocks(t *testing.T) {
	want := []string{"3:no-comments:comment", "7:no-comments:comment", "10:no-comments:comment"}
	if got := findings(t, "Refused.java"); !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestAllowsJavaDirectivesLicenseHeadersAndDeprecations(t *testing.T) {
	if got := findings(t, "Allowed.java"); len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestAllowsTheWholeHeaderOfAGeneratedTypeScriptFile(t *testing.T) {
	if got := findings(t, "generated.ts"); len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestRefusesACommentBelowTheHeaderOfAGeneratedTypeScriptFile(t *testing.T) {
	if got, want := findings(t, "generated_body.ts"), []string{"5:no-comments:comment"}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestEachDirectiveIsAllowedAndItsLookalikeIsRefused(t *testing.T) {
	for _, tc := range []struct {
		path, allowed, refused string
	}{
		{"a.ts", "// eslint-disable-next-line no-console", "// eslint is configured elsewhere"},
		{"a.ts", "/* eslint-disable */", "/* disable eslint here */"},
		{"a.ts", "/* eslint-enable */", "/* enable eslint */"},
		{"a.ts", "// @ts-expect-error wrong on purpose", "// expect an error from ts"},
		{"a.ts", "// prettier-ignore", "// prettier would reflow this"},
		{"a.ts", "/// <reference types=\"node\" />", "/// a triple slash note"},
		{"a.ts", "//# sourceMappingURL=a.js.map", "// source map lives in a.js.map"},
		{"a.ts", "// biome-ignore lint: reason", "// biome would flag this"},
		{"A.java", "//noinspection unused", "// inspection says unused"},
		{"A.java", "// noinspection unused", "// no inspections here"},
		{"A.java", "// CHECKSTYLE:OFF", "// checkstyle is off here"},
		{"A.java", "// NOSONAR", "// sonar flags this"},
		{"a.ts", "/** @deprecated use b */", "/** Prefer b. @deprecated use b */"},
	} {
		for src, want := range map[string]int{tc.allowed: 0, tc.refused: 1} {
			got := nocomments.Rule{}.Check(rule.File{Path: tc.path, Src: []byte("x();\n" + src + "\ny();\n")})
			if len(got) != want {
				t.Errorf("%s %q: %d finding(s), want %d", tc.path, src, len(got), want)
			}
		}
	}
}

func TestRefusesTsIgnoreAndPointsAtTsExpectError(t *testing.T) {
	got := lines(nocomments.Rule{}.Check(rule.File{Path: "a.tsx", Src: []byte("x();\n// @ts-ignore\ny();\n")}))
	if want := []string{"2:no-comments:ts-ignore"}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestALicenseWordBelowTheFirstCodeIsNotAHeader(t *testing.T) {
	got := lines(nocomments.Rule{}.Check(rule.File{Path: "a.js", Src: []byte("x();\n// Copyright 2026\n")}))
	if want := []string{"2:no-comments:comment"}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestANoteSeparatedFromTheLicenseHeaderByABlankLineIsRefused(t *testing.T) {
	src := "// Copyright 2026 The atlas Authors\n\n// a note before the code\nx();\n"
	got := lines(nocomments.Rule{}.Check(rule.File{Path: "a.mjs", Src: []byte(src)}))
	if want := []string{"3:no-comments:comment"}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}
