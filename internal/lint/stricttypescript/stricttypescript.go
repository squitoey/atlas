package stricttypescript

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/squitoey/atlas/internal/lint/clike"
	"github.com/squitoey/atlas/internal/lint/rule"
)

const (
	ID             = "strict-typescript"
	StrictBase     = "tsconfig.strict.json"
	AnyMessage     = "any switches type checking off for everything it touches; use unknown and narrow it, or name the type"
	NonNullMessage = "a non-null assertion claims a value is there without checking; narrow it with a check, or fix the type so it cannot be missing"
)

var Flags = []string{
	"strict",
	"noUncheckedIndexedAccess",
	"exactOptionalPropertyTypes",
	"noImplicitOverride",
	"noPropertyAccessFromIndexSignature",
	"noFallthroughCasesInSwitch",
	"useUnknownInCatchVariables",
}

var impliedByStrict = map[string]bool{"useUnknownInCatchVariables": true}

type pattern struct {
	re      *regexp.Regexp
	message string
}

var patterns = []pattern{
	{regexp.MustCompile(`\bas\s+any\b`), AnyMessage},
	{regexp.MustCompile(`<\s*any\s*>`), AnyMessage},
	{regexp.MustCompile(`:\s*any\b`), AnyMessage},
	{regexp.MustCompile(`[\w$)\]]!\s*\.`), NonNullMessage},
	{regexp.MustCompile(`[\w$)\]]!\s*\)`), NonNullMessage},
}

var fixtureDirs = []string{"testdata", "fixtures", "__fixtures__"}

type Rule struct{}

func (Rule) CheckRepo(files []rule.File) []rule.Finding {
	configs := map[string]rule.File{}
	for _, f := range files {
		if !f.Symlink && strings.HasSuffix(f.Path, ".json") {
			configs[f.Path] = f
		}
	}
	var findings []rule.Finding
	for _, f := range files {
		switch {
		case f.Symlink:
		case isTSConfig(f.Path):
			findings = append(findings, checkConfig(f, configs)...)
		case clike.IsTypeScript(f.Path) && !inFixtures(f.Path):
			findings = append(findings, checkSource(f)...)
		}
	}
	return findings
}

func isTSConfig(p string) bool {
	ok, _ := path.Match("tsconfig*.json", path.Base(p))
	return ok
}

func inFixtures(p string) bool {
	for _, dir := range strings.Split(path.Dir(p), "/") {
		if slices.Contains(fixtureDirs, dir) {
			return true
		}
	}
	return false
}

func checkSource(f rule.File) []rule.Finding {
	src := clike.Scan(f.Src, clike.TypeScript)
	if src.Generated() {
		return nil
	}
	var findings []rule.Finding
	for _, p := range patterns {
		for _, loc := range p.re.FindAllIndex(src.Bare, -1) {
			findings = append(findings, rule.Finding{Path: f.Path, Line: src.Line(loc[0]), Rule: ID, Message: p.message})
		}
	}
	return findings
}

type tsconfig struct {
	Extends         json.RawMessage `json:"extends"`
	CompilerOptions map[string]any  `json:"compilerOptions"`
}

func checkConfig(f rule.File, configs map[string]rule.File) []rule.Finding {
	opts, err := effective(f, configs, map[string]bool{})
	if err != nil {
		return []rule.Finding{{Path: f.Path, Line: 1, Rule: ID, Message: "tsconfig does not parse, so its strictness is unknown: " + err.Error()}}
	}
	var findings []rule.Finding
	for _, flag := range Flags {
		on, set := opts[flag]
		if !set && impliedByStrict[flag] {
			on = opts["strict"]
		}
		if !on {
			findings = append(findings, rule.Finding{Path: f.Path, Line: 1, Rule: ID, Message: fmt.Sprintf(
				"compilerOptions.%s is not true, so the compiler lets unchecked types through; extend atlas configs/%s or set it true", flag, StrictBase)})
		}
	}
	return findings
}

func effective(f rule.File, configs map[string]rule.File, seen map[string]bool) (map[string]bool, error) {
	seen[f.Path] = true
	var cfg tsconfig
	if err := json.Unmarshal(StripJSONC(f.Src), &cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", f.Path, err)
	}
	parents, err := extendsList(cfg.Extends)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Path, err)
	}
	opts := map[string]bool{}
	for _, parent := range parents {
		if strings.HasSuffix(parent, StrictBase) {
			for _, flag := range Flags {
				opts[flag] = true
			}
			continue
		}
		base, ok := resolve(f.Path, parent, configs)
		if !ok || seen[base.Path] {
			continue
		}
		inherited, err := effective(base, configs, seen)
		if err != nil {
			return nil, err
		}
		for k, v := range inherited {
			opts[k] = v
		}
	}
	for _, flag := range Flags {
		if v, ok := cfg.CompilerOptions[flag].(bool); ok {
			opts[flag] = v
		}
	}
	return opts, nil
}

func extendsList(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}, nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil {
		return nil, fmt.Errorf("extends is neither a string nor a list of strings: %w", err)
	}
	return many, nil
}

func resolve(from, target string, configs map[string]rule.File) (rule.File, bool) {
	if !strings.HasPrefix(target, "./") && !strings.HasPrefix(target, "../") {
		return rule.File{}, false
	}
	p := path.Join(path.Dir(from), target)
	if f, ok := configs[p]; ok {
		return f, true
	}
	f, ok := configs[p+".json"]
	return f, ok
}

func StripJSONC(src []byte) []byte {
	out := make([]byte, 0, len(src))
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j, len(src)-1)
			out = append(out, src[i:j+1]...)
			i = j
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			i--
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			i += 2
			for i+1 < len(src) && (src[i] != '*' || src[i+1] != '/') {
				i++
			}
			i++
		case c == ']' || c == '}':
			trimTrailingComma(&out)
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

func trimTrailingComma(out *[]byte) {
	k := len(*out) - 1
	for k >= 0 && strings.ContainsRune(" \t\r\n", rune((*out)[k])) {
		k--
	}
	if k >= 0 && (*out)[k] == ',' {
		*out = append((*out)[:k], (*out)[k+1:]...)
	}
}
