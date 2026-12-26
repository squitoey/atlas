package testbehavior_test

import (
	"slices"
	"strconv"
	"testing"

	"github.com/squitoey/atlas/internal/lint/rule"
	"github.com/squitoey/atlas/internal/lint/testbehavior"
)

func check(p, src string) []string {
	found := (testbehavior.Rule{}).Check(rule.File{Path: p, Src: []byte(src)})
	out := make([]string, 0, len(found))
	for _, f := range found {
		what := "mock-self"
		if f.Message == testbehavior.NoAssertMessage {
			what = "no-assert"
		}
		out = append(out, strconv.Itoa(f.Line)+":"+f.Rule+":"+what)
	}
	return out
}

const tsAssert = "\nit('adds', () => { expect(add(1)).toBe(2); });\n"

func TestRefusesATypeScriptTestThatMocksTheModuleItTests(t *testing.T) {
	for _, tc := range []struct{ path, mock string }{
		{"src/price.test.ts", "vi.mock('./price');"},
		{"src/price.spec.ts", `vi.mock("./price.js", () => ({}));`},
		{"src/price.test.tsx", "jest.mock(`../src/price`);"},
		{"src/price.spec.tsx", "jest.doMock('./price.ts');"},
		{"src/price.test.ts", "vi.doMock( './price' );"},
	} {
		if got, want := check(tc.path, tc.mock+tsAssert), []string{"1:test-behavior:mock-self"}; !slices.Equal(got, want) {
			t.Errorf("%s %s: findings %v, want %v", tc.path, tc.mock, got, want)
		}
	}
}

func TestAllowsATypeScriptTestThatMocksWhatTheUnitCalls(t *testing.T) {
	for _, mock := range []string{
		"vi.mock('./db');",
		"vi.mock('./pricing');",
		"jest.mock('price');",
		"const s = \"vi.mock('./price')\";",
		"// vi.mock('./price')\n",
	} {
		if got := check("src/price.test.ts", mock+tsAssert); len(got) != 0 {
			t.Errorf("%s: findings %v, want none", mock, got)
		}
	}
}

const javaAssert = "\n  @Test void adds() { assertEquals(2, add(1)); }\n}\n"

func TestRefusesAJavaTestThatMocksTheClassItTests(t *testing.T) {
	for _, tc := range []struct{ path, body string }{
		{"src/test/java/PriceTest.java", "class PriceTest {\n  Price p = mock(Price.class);"},
		{"src/test/java/PriceTests.java", "class PriceTests {\n  Price p = Mockito.mock( Price.class );"},
		{"src/test/java/PriceIT.java", "class PriceIT {\n  Price p = spy(Price.class);"},
		{"src/test/java/PriceTest.java", "class PriceTest {\n  @Mock private Price price;"},
		{"src/test/java/PriceTest.java", "class PriceTest {\n  @Mock(answer = RETURNS_DEEP_STUBS)\n  Price price;"},
		{"src/test/java/PriceTest.java", "class PriceTest {\n  @Spy final Price price = new Price();"},
	} {
		if got, want := check(tc.path, tc.body+javaAssert), []string{"2:test-behavior:mock-self"}; !slices.Equal(got, want) {
			t.Errorf("%s %q: findings %v, want %v", tc.path, tc.body, got, want)
		}
	}
}

func TestAllowsAJavaTestThatMocksItsCollaborators(t *testing.T) {
	for _, body := range []string{
		"class PriceTest {\n  Repo r = mock(Repo.class);",
		"class PriceTest {\n  Repo r = mock(PriceRepo.class);",
		"class PriceTest {\n  @Mock private PriceRepo repo;",
		"class PriceTest {\n  String s = \"mock(Price.class)\";",
	} {
		if got := check("PriceTest.java", body+javaAssert); len(got) != 0 {
			t.Errorf("%q: findings %v, want none", body, got)
		}
	}
}

func TestRefusesATestFileThatAssertsNothing(t *testing.T) {
	for p, src := range map[string]string{
		"a.test.ts":   "it('runs', () => { add(1); });\n",
		"a.spec.tsx":  "it('runs', () => { render(); /* expect(x) */ });\n",
		"ATest.java":  "class ATest { @Test void runs() { add(1); } }\n",
		"ATests.java": "class ATests { @Test void runs() { String s = \"assertEquals(1, 1)\"; } }\n",
		"AIT.java":    "class AIT { @Test void runs() { add(1); } }\n",
		"b/c.test.ts": "import { expect } from 'vitest';\nit('runs', () => add(1));\n",
	} {
		if got, want := check(p, src), []string{"1:test-behavior:no-assert"}; !slices.Equal(got, want) {
			t.Errorf("%s: findings %v, want %v", p, got, want)
		}
	}
}

func TestEachAssertionFormCountsAsAnAssertion(t *testing.T) {
	for p, src := range map[string]string{
		"expect.test.ts":     "it('a', () => { expect(add(1)).toBe(2); });",
		"typeof.test.ts":     "it('a', () => { expectTypeOf(add).toBeFunction(); });",
		"assert.test.ts":     "it('a', () => { assert.equal(add(1), 2); });",
		"assertcall.test.ts": "it('a', () => { assert(add(1) === 2); });",
		"should.test.ts":     "it('a', () => { add(1).should.equal(2); });",
		"throws.test.ts":     "it('a', () => { (() => add()).toThrow(); });",
		"AssertTest.java":    "class AssertTest { void a() { assertEquals(2, add(1)); } }",
		"ThatTest.java":      "class ThatTest { void a() { assertThat(add(1)).isEqualTo(2); } }",
		"VerifyTest.java":    "class VerifyTest { void a() { verify(repo).save(x); } }",
		"FailTest.java":      "class FailTest { void a() { fail(\"never\"); } }",
		"KeywordTest.java":   "class KeywordTest { void a() { assert add(1) == 2; } }",
		"ThrowsTest.java":    "class ThrowsTest { void a() { assertThrows(E.class, () -> add()); } }",
		"ShouldTest.java":    "class ShouldTest { void a() { shouldEqual(2, add(1)); } }",
	} {
		if got := check(p, src); len(got) != 0 {
			t.Errorf("%s: findings %v, want none", p, got)
		}
	}
}

func TestAFileWithNoTestCasesIsAHelperNotATestThatAssertsNothing(t *testing.T) {
	for p, src := range map[string]string{
		"src/test/java/ServicesForTests.java": "class ServicesForTests { static Repo repo() { return new Repo(); } }",
		"src/test/java/RepoBaseTest.java":     "abstract class RepoBaseTest { @BeforeEach void setUp() {} }",
		"src/setup.test.ts":                   "export const fixture = make();",
	} {
		if got := check(p, src); len(got) != 0 {
			t.Errorf("%s: findings %v, want none", p, got)
		}
	}
	for p, src := range map[string]string{
		"ParamTest.java":     "class ParamTest { @ParameterizedTest void a(int x) { add(x); } }",
		"FactoryTest.java":   "class FactoryTest { @TestFactory Stream<DynamicTest> a() { return null; } }",
		"QualifiedIT.java":   "class QualifiedIT { @org.junit.jupiter.api.Test void a() { add(1); } }",
		"each.test.ts":       "it.each([1])('runs', (n) => add(n));",
		"named.spec.ts":      "test('runs', () => add(1));",
		"concurrent.test.ts": "test.concurrent('runs', async () => add(1));",
	} {
		if got, want := check(p, src), []string{"1:test-behavior:no-assert"}; !slices.Equal(got, want) {
			t.Errorf("%s: findings %v, want %v", p, got, want)
		}
	}
}

func TestIgnoresJavaClassesUnderSrcMainThatOnlyLookLikeTests(t *testing.T) {
	src := "class PriceTest { @Test void a() { Price p = mock(Price.class); } }"
	if got := check("src/main/java/PriceTest.java", src); len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
	if got := check("src/test/java/PriceTest.java", src); len(got) != 2 {
		t.Fatalf("findings %v, want the mock and the missing assertion", got)
	}
}

func TestIgnoresFilesThatAreNotTests(t *testing.T) {
	for _, p := range []string{"src/price.ts", "src/Price.java", "src/test.ts", "Test.java", "src/price.test.js"} {
		if got := check(p, "vi.mock('./price');\n"); len(got) != 0 {
			t.Errorf("%s: findings %v, want none", p, got)
		}
	}
}
