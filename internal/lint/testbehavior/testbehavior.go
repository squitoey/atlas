package testbehavior

import (
	"path"
	"regexp"
	"strings"

	"github.com/squitoey/atlas/internal/lint/clike"
	"github.com/squitoey/atlas/internal/lint/rule"
)

const (
	ID              = "test-behavior"
	MockSelfMessage = "the test mocks the unit it tests, so it checks the mock, not the code; mock only what the unit calls across a boundary"
	NoAssertMessage = "the test file asserts nothing, so it would pass if every function returned undefined; assert on what the unit returns or does"
)

var (
	tsSuffixes   = []string{".test.ts", ".spec.ts", ".test.tsx", ".spec.tsx"}
	javaSuffixes = []string{"Tests.java", "Test.java", "IT.java"}
	tsModuleExts = []string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".mts", ".cts"}
	tsMock       = regexp.MustCompile(`\b(?:vi|jest)\.(?:mock|doMock)\(\s*['"` + "`" + `]([^'"` + "`" + `]*)['"` + "`" + `]`)
	assertion    = regexp.MustCompile(`\b(?:expect\w*|assert\w*|verify\w*|should\w*|fail)\s*[(.]|\.should\b|\.toThrow\w*\s*\(|\bassert\s+[\w!(]`)
	tsTestCase   = regexp.MustCompile(`\b(?:it|test)(?:\.\w+)*\s*\(`)
	javaTestCase = regexp.MustCompile(`@(?:\w+\.)*(?:\w*Test|TestFactory|TestTemplate)\b`)
)

type Rule struct{}

func (Rule) Check(f rule.File) []rule.Finding {
	if f.Symlink {
		return nil
	}
	base := path.Base(f.Path)
	if unit, ok := cut(base, tsSuffixes); ok {
		src := clike.Scan(f.Src, clike.TypeScript)
		return append(tsSelfMocks(f.Path, unit, src), noAssertion(f.Path, src, tsTestCase)...)
	}
	if unit, ok := cut(base, javaSuffixes); ok && unit != "" && !strings.Contains("/"+f.Path, "/src/main/") {
		src := clike.Scan(f.Src, clike.Java)
		return append(javaSelfMocks(f.Path, unit, src), noAssertion(f.Path, src, javaTestCase)...)
	}
	return nil
}

func cut(base string, suffixes []string) (string, bool) {
	for _, suffix := range suffixes {
		if unit, ok := strings.CutSuffix(base, suffix); ok {
			return unit, true
		}
	}
	return "", false
}

func tsSelfMocks(p, unit string, src *clike.Source) []rule.Finding {
	var findings []rule.Finding
	for _, m := range tsMock.FindAllSubmatchIndex(src.Bare, -1) {
		target := string(src.Code[m[2]:m[3]])
		if !strings.HasPrefix(target, "./") && !strings.HasPrefix(target, "../") {
			continue
		}
		name := path.Base(target)
		for _, ext := range tsModuleExts {
			name = strings.TrimSuffix(name, ext)
		}
		if name == unit {
			findings = append(findings, rule.Finding{Path: p, Line: src.Line(m[0]), Rule: ID, Message: MockSelfMessage})
		}
	}
	return findings
}

func javaSelfMocks(p, unit string, src *clike.Source) []rule.Finding {
	name := regexp.QuoteMeta(unit)
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`\b(?:mock|spy)\(\s*` + name + `\.class\b`),
		regexp.MustCompile(`@(?:Mock|Spy)\b(?:\s*\([^)]*\))?\s+(?:(?:private|protected|public|final|static)\s+)*` + name + `\b`),
	}
	var findings []rule.Finding
	for _, re := range patterns {
		for _, loc := range re.FindAllIndex(src.Bare, -1) {
			findings = append(findings, rule.Finding{Path: p, Line: src.Line(loc[0]), Rule: ID, Message: MockSelfMessage})
		}
	}
	return findings
}

func noAssertion(p string, src *clike.Source, testCase *regexp.Regexp) []rule.Finding {
	if !testCase.Match(src.Bare) || assertion.Match(src.Bare) {
		return nil
	}
	return []rule.Finding{{Path: p, Line: 1, Rule: ID, Message: NoAssertMessage}}
}
