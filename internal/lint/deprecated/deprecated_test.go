package deprecated_test

import (
	"slices"
	"strconv"
	"testing"

	"github.com/squitoey/atlas/internal/lint/deprecated"
	"github.com/squitoey/atlas/internal/lint/rule"
)

func check(files map[string]string) []string {
	list := make([]rule.File, 0, len(files))
	for name, body := range files {
		list = append(list, rule.File{Path: name, Src: []byte(body)})
	}
	slices.SortFunc(list, func(a, b rule.File) int {
		if a.Path < b.Path {
			return -1
		}
		return 1
	})
	found := (deprecated.Rule{}).CheckRepo(list)
	out := make([]string, 0, len(found))
	for _, f := range found {
		out = append(out, f.Path+":"+strconv.Itoa(f.Line)+":"+f.Rule)
	}
	return out
}

func TestRefusesACallerOfEachKindOfDeprecatedTypeScriptExport(t *testing.T) {
	for _, decl := range []string{
		"export function Old() {}",
		"export async function Old() {}",
		"export function* Old() {}",
		"export default function Old() {}",
		"export const Old = 1;",
		"export let Old = 1;",
		"export var Old = 1;",
		"export class Old {}",
		"export abstract class Old {}",
		"export interface Old {}",
		"export type Old = string;",
		"export enum Old { A }",
		"export const enum Old { A }",
		"export declare const Old: number;",
		"export namespace Old {}",
	} {
		got := check(map[string]string{
			"src/old.ts":  "/** @deprecated use New */\n" + decl + "\nconst self = Old;\n",
			"src/use.tsx": "import { Old } from './old';\n\nrender(Old);\n",
		})
		if want := []string{"src/use.tsx:1:deprecated-callers", "src/use.tsx:3:deprecated-callers"}; !slices.Equal(got, want) {
			t.Errorf("%s: findings %v, want %v", decl, got, want)
		}
	}
}

func TestAllowsTypeScriptThatOnlyNamesTheDeprecatedSymbolInTextOrInsideLongerNames(t *testing.T) {
	got := check(map[string]string{
		"src/old.ts":  "/**\n * @deprecated use New\n */\nexport function Old() {}\n",
		"src/use.ts":  "const s = 'Old';\n// Old\nconst t = `Old ${OldName}`;\nconst OldName = $Old + Old_ + oldValue;\n",
		"src/new.ts":  "/** New does the same. */\nexport function New() {}\n",
		"src/more.js": "export const fresh = New();\n",
	})
	if len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestADeprecatedTypeScriptSymbolHasNoEffectOnJava(t *testing.T) {
	got := check(map[string]string{
		"src/old.ts":   "/** @deprecated use New */\nexport function Old() {}\n",
		"src/Use.java": "class Use { void run() { Old(); } }\n",
	})
	if len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestRefusesACallerOfEachKindOfDeprecatedJavaDeclaration(t *testing.T) {
	for _, decl := range []string{
		"@Deprecated public void Old() {}",
		"@Deprecated(since = \"2\", forRemoval = true) public static <T> List<T> Old(T t) { return null; }",
		"@Deprecated @Override public String Old() { return \"\"; }",
		"@SuppressWarnings(\"unused\") @Deprecated\n  @Nullable(reason = \"x\") String Old() { return null; }",
		"@java.lang.Deprecated int Old;",
		"@Deprecated private static final Map<String, Integer> Old = Map.of();",
		"@Deprecated class Old extends Base {}",
		"@Deprecated public interface Old {}",
		"@Deprecated enum Old { A }",
		"@Deprecated record Old(int a) {}",
	} {
		got := check(map[string]string{
			"src/Lib.java": "package x;\nclass Lib {\n  " + decl + "\n}\n",
			"src/Use.java": "package x;\nclass Use {\n  void run() { new Lib().Old(); }\n}\n",
		})
		if want := []string{"src/Use.java:3:deprecated-callers"}; !slices.Equal(got, want) {
			t.Errorf("%s: findings %v, want %v", decl, got, want)
		}
	}
}

func TestRefusesACallerOfADeprecatedJavaEnumConstant(t *testing.T) {
	got := check(map[string]string{
		"src/Kind.java": "enum Kind {\n  @Deprecated OLD_KIND,\n  NEW_KIND\n}\n",
		"src/Use.java":  "class Use { Kind k = Kind.OLD_KIND; Kind n = Kind.NEW_KIND; }\n",
	})
	if want := []string{"src/Use.java:1:deprecated-callers"}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}

func TestAllowsJavaThatOnlyMentionsTheDeprecatedNameInStringsOrComments(t *testing.T) {
	got := check(map[string]string{
		"src/Lib.java": "class Lib {\n  @Deprecated void old() {}\n  void current() { old(); }\n}\n",
		"src/Use.java": "class Use {\n  String s = \"old()\";\n  void run() { holder(); oldest(); }\n}\n",
	})
	if len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestANameDeprecatedInSeveralFilesIsReportedOncePerLineAndNotInAnyDeclaringFile(t *testing.T) {
	files := []rule.File{
		{Path: "src/Dao.java", Src: []byte("interface Dao {\n  @Deprecated Row loadOld(int id);\n}\n")},
		{Path: "src/SqlDao.java", Src: []byte("class SqlDao implements Dao {\n  @Deprecated @Override public Row loadOld(int id) { return loadOld(id, 0); }\n}\n")},
		{Path: "src/Use.java", Src: []byte("class Use {\n  Row r = dao.loadOld(1); Row s = dao.loadOld(2);\n}\n")},
	}
	got := (deprecated.Rule{}).CheckRepo(files)
	if len(got) != 1 || got[0].Path != "src/Use.java" || got[0].Line != 2 || got[0].Message != deprecated.Message("loadOld", "src/Dao.java, src/SqlDao.java") {
		t.Fatalf("findings %+v, want one on src/Use.java:2 naming both declarations", got)
	}
}

func TestTheMessageNamesTheSymbolItsFileAndTheNameMatchLimit(t *testing.T) {
	if got, want := deprecated.Message("Old", "src/old.ts"),
		"Old is deprecated in src/old.ts; move this caller to its replacement, then delete it. "+
			"The match is by name, so a different symbol with the same name counts too: rename one of them"; got != want {
		t.Fatalf("message %q, want %q", got, want)
	}
}
