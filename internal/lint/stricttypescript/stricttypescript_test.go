package stricttypescript_test

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/lint/rule"
	"github.com/squitoey/atlas/internal/lint/stricttypescript"
)

func check(files map[string]string) []string {
	list := make([]rule.File, 0, len(files))
	for name, body := range files {
		list = append(list, rule.File{Path: name, Src: []byte(body)})
	}
	found := (stricttypescript.Rule{}).CheckRepo(list)
	out := make([]string, 0, len(found))
	for _, f := range found {
		what := f.Message
		for _, flag := range stricttypescript.Flags {
			if strings.Contains(f.Message, "compilerOptions."+flag+" ") {
				what = flag
			}
		}
		switch f.Message {
		case stricttypescript.AnyMessage:
			what = "any"
		case stricttypescript.NonNullMessage:
			what = "non-null"
		}
		out = append(out, f.Path+":"+strconv.Itoa(f.Line)+":"+f.Rule+":"+what)
	}
	slices.Sort(out)
	return out
}

func TestTheShippedStrictBaseSetsEveryFlagTheRuleChecks(t *testing.T) {
	body, err := os.ReadFile("../../../configs/" + stricttypescript.StrictBase)
	if err != nil {
		t.Fatal(err)
	}
	if got := check(map[string]string{"configs/" + stricttypescript.StrictBase: string(body)}); len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestTheShippedEslintConfigTurnsOnEveryStrictRule(t *testing.T) {
	body, err := os.ReadFile("../../../configs/eslint.strict.mjs")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"tseslint.configs.strictTypeChecked",
		`"@typescript-eslint/no-explicit-any": "error"`,
		`"@typescript-eslint/no-non-null-assertion": "error"`,
		`"@typescript-eslint/no-unsafe-argument": "error"`,
		`"@typescript-eslint/no-unsafe-assignment": "error"`,
		`"@typescript-eslint/no-unsafe-call": "error"`,
		`"@typescript-eslint/no-unsafe-member-access": "error"`,
		`"@typescript-eslint/no-unsafe-return": "error"`,
		`"@typescript-eslint/switch-exhaustiveness-check": [`,
		`"@typescript-eslint/consistent-type-assertions": ["error", { assertionStyle: "never" }]`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("eslint.strict.mjs lacks %s", want)
		}
	}
}

func TestATSConfigThatExtendsTheStrictBasePasses(t *testing.T) {
	for _, extends := range []string{
		`"../node_modules/atlas/configs/tsconfig.strict.json"`,
		`["./tsconfig.paths.json", "atlas/configs/tsconfig.strict.json"]`,
	} {
		got := check(map[string]string{"app/tsconfig.json": `{
			// the compiler allows comments and trailing commas
			"extends": ` + extends + `,
			"compilerOptions": {"outDir": "dist",},
		}`})
		if len(got) != 0 {
			t.Errorf("extends %s: findings %v, want none", extends, got)
		}
	}
}

func TestATSConfigThatSetsEveryFlagPassesAndStrictImpliesUnknownInCatch(t *testing.T) {
	got := check(map[string]string{"tsconfig.json": `{"compilerOptions": {
		"strict": true, "noUncheckedIndexedAccess": true, "exactOptionalPropertyTypes": true,
		"noImplicitOverride": true, "noPropertyAccessFromIndexSignature": true, "noFallthroughCasesInSwitch": true
	}}`})
	if len(got) != 0 {
		t.Fatalf("findings %v, want none", got)
	}
}

func TestEachMissingFlagIsNamedBecauseTheCompilerLetsUncheckedTypesThroughWithoutIt(t *testing.T) {
	for _, flag := range stricttypescript.Flags {
		opts := make([]string, 0, len(stricttypescript.Flags))
		for _, other := range stricttypescript.Flags {
			opts = append(opts, strconv.Quote(other)+": "+strconv.FormatBool(other != flag))
		}
		got := check(map[string]string{"tsconfig.app.json": `{"compilerOptions": {` + strings.Join(opts, ", ") + `}}`})
		if want := []string{"tsconfig.app.json:1:strict-typescript:" + flag}; !slices.Equal(got, want) {
			t.Errorf("%s off: findings %v, want %v", flag, got, want)
		}
	}
}

func TestAConfigWithNoOptionsIsMissingEveryFlag(t *testing.T) {
	if got := check(map[string]string{"web/tsconfig.json": `{}`}); len(got) != len(stricttypescript.Flags) {
		t.Fatalf("findings %v, want one per flag", got)
	}
}

func TestStrictnessIsInheritedThroughLocalExtendsAndAChildCanStillTurnAFlagOff(t *testing.T) {
	files := map[string]string{
		"tsconfig.json":          `{"extends": "./configs/tsconfig.strict.json"}`,
		"app/tsconfig.app.json":  `{"extends": "../tsconfig"}`,
		"app/tsconfig.spec.json": `{"extends": "../tsconfig.json", "compilerOptions": {"noImplicitOverride": false}}`,
		"lib/tsconfig.json":      `{"extends": "./base.json"}`,
		"lib/base.json":          `{"extends": "./tsconfig.json"}`,
	}
	got := check(files)
	if !slices.Contains(got, "app/tsconfig.spec.json:1:strict-typescript:noImplicitOverride") {
		t.Errorf("findings %v, want the spec config's flag turned off", got)
	}
	for _, f := range got {
		if strings.HasPrefix(f, "app/tsconfig.app.json") || strings.HasPrefix(f, "tsconfig.json") {
			t.Errorf("finding %s, want strictness inherited", f)
		}
	}
	if n := len(got) - 1; n != len(stricttypescript.Flags) {
		t.Errorf("findings %v, want every flag on the cyclic lib config", got)
	}
}

func TestATSConfigThatDoesNotParseIsAFinding(t *testing.T) {
	got := check(map[string]string{"tsconfig.json": `{"compilerOptions": `})
	if len(got) != 1 || !strings.Contains(got[0], "does not parse") {
		t.Fatalf("findings %v, want one parse finding", got)
	}
}

func TestEachBackstopPatternFiresInCodeButNotInStringsCommentsOrFixtures(t *testing.T) {
	for _, tc := range []struct{ name, fires, passes, what string }{
		{"as any", "const x = y as any;", "const x = y as unknown; const s = 'y as any';", "any"},
		{"angle any", "const x = <any>y;", "const x = `<any>`;", "any"},
		{"generic any", "const x: Array<any> = [];", "const x: Array<unknown> = [];", "any"},
		{"annotated any", "function f(a: any) {}", "function f(a: anything) {}", "any"},
		{"non-null member", "const n = user!.name;", "const n = user?.name; const s = \"user!.name\";", "non-null"},
		{"non-null call argument", "send(user!);", "send(!user); if (a !== b) {}", "non-null"},
		{"non-null after a call", "const n = find()!.name;", "const n = find()?.name; // find()!.name", "non-null"},
	} {
		if got, want := check(map[string]string{"src/a.ts": tc.fires}), []string{"src/a.ts:1:strict-typescript:" + tc.what}; !slices.Equal(got, want) {
			t.Errorf("%s fires: findings %v, want %v", tc.name, got, want)
		}
		if got := check(map[string]string{"src/a.ts": tc.passes}); len(got) != 0 {
			t.Errorf("%s passes: findings %v, want none", tc.name, got)
		}
		if got := check(map[string]string{"src/__fixtures__/a.ts": tc.fires, "fixtures/b.tsx": tc.fires}); len(got) != 0 {
			t.Errorf("%s in fixtures: findings %v, want none", tc.name, got)
		}
	}
}

func TestTheBackstopSkipsJavaScriptAndGeneratedFiles(t *testing.T) {
	got := check(map[string]string{
		"a.js":       "const x = y!.z;",
		"gen/api.ts": "// Code generated by openapi. DO NOT EDIT.\nexport const x: any = 1;\n",
		"src/b.tsx":  "export const x: any = 1;\n",
		"src/c.mts":  "export const x = y as any;\n",
	})
	if want := []string{"src/b.tsx:1:strict-typescript:any", "src/c.mts:1:strict-typescript:any"}; !slices.Equal(got, want) {
		t.Fatalf("findings %v, want %v", got, want)
	}
}
