package deprecated

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/squitoey/atlas/internal/lint/clike"
	"github.com/squitoey/atlas/internal/lint/rule"
)

const ID = "deprecated-callers"

var (
	tsExport = regexp.MustCompile(`^\s*export\s+(?:default\s+)?(?:declare\s+)?(?:abstract\s+)?(?:async\s+)?` +
		`(?:function\s*\*?|const\s+enum|const|let|var|class|interface|type|enum|namespace)\s+([A-Za-z_$][\w$]*)`)
	javaDeprecated = regexp.MustCompile(`@(?:java\.lang\.)?Deprecated\b`)
	javaAnnotation = regexp.MustCompile(`^\s*@[\w.]+`)
	javaTypeDecl   = regexp.MustCompile(`\b(?:class|interface|enum|record)\s+([A-Za-z_$][\w$]*)`)
	identifier     = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
	word           = regexp.MustCompile(`[\w$]+`)
)

type key struct {
	lang clike.Lang
	name string
}

type Rule struct{}

func (Rule) CheckRepo(files []rule.File) []rule.Finding {
	sources := map[string]*clike.Source{}
	langs := map[string]clike.Lang{}
	declarers := map[key][]string{}
	for _, f := range files {
		lang, ok := clike.LangOf(f.Path)
		if !ok || f.Symlink {
			continue
		}
		src := clike.Scan(f.Src, lang)
		sources[f.Path] = src
		langs[f.Path] = lang
		for _, name := range declared(src, lang) {
			k := key{lang: lang, name: name}
			if !slices.Contains(declarers[k], f.Path) {
				declarers[k] = append(declarers[k], f.Path)
			}
		}
	}
	if len(declarers) == 0 {
		return nil
	}
	var findings []rule.Finding
	for _, f := range files {
		src, ok := sources[f.Path]
		if !ok {
			continue
		}
		findings = append(findings, references(f.Path, langs[f.Path], src, declarers)...)
	}
	return findings
}

func references(p string, lang clike.Lang, src *clike.Source, declarers map[key][]string) []rule.Finding {
	var findings []rule.Finding
	reported := map[string]int{}
	for _, loc := range word.FindAllIndex(src.Bare, -1) {
		name := string(src.Bare[loc[0]:loc[1]])
		paths, ok := declarers[key{lang: lang, name: name}]
		if !ok || slices.Contains(paths, p) {
			continue
		}
		line := src.Line(loc[0])
		if reported[name] == line {
			continue
		}
		reported[name] = line
		findings = append(findings, rule.Finding{Path: p, Line: line, Rule: ID, Message: Message(name, strings.Join(paths, ", "))})
	}
	return findings
}

func Message(name, where string) string {
	return fmt.Sprintf("%s is deprecated in %s; move this caller to its replacement, then delete it. "+
		"The match is by name, so a different symbol with the same name counts too: rename one of them", name, where)
}

func declared(src *clike.Source, lang clike.Lang) []string {
	if lang == clike.Java {
		return javaDeclared(src.Bare)
	}
	var names []string
	for _, c := range src.Comments {
		if !strings.HasPrefix(c.Text, "/**") || !strings.Contains(c.Text, "@deprecated") {
			continue
		}
		if m := tsExport.FindSubmatch(src.Bare[c.End:]); m != nil {
			names = append(names, string(m[1]))
		}
	}
	return names
}

func javaDeclared(bare []byte) []string {
	var names []string
	for _, loc := range javaDeprecated.FindAllIndex(bare, -1) {
		rest := skipParens(bare[loc[1]:])
		for {
			m := javaAnnotation.FindIndex(rest)
			if m == nil || strings.HasPrefix(strings.TrimSpace(string(rest[m[0]:m[1]])), "@interface") {
				break
			}
			rest = skipParens(rest[m[1]:])
		}
		head := rest[:declarationEnd(rest)]
		if m := javaTypeDecl.FindSubmatch(head); m != nil {
			names = append(names, string(m[1]))
			continue
		}
		if ids := identifier.FindAll(head, -1); len(ids) > 0 {
			names = append(names, string(ids[len(ids)-1]))
		}
	}
	return names
}

func declarationEnd(rest []byte) int {
	angles := 0
	for i, c := range rest {
		switch {
		case c == '<':
			angles++
		case c == '>':
			angles--
		case angles <= 0 && slices.Contains([]byte("(=;{,"), c):
			return i
		}
	}
	return len(rest)
}

func skipParens(rest []byte) []byte {
	trimmed := strings.TrimLeft(string(rest), " \t\r\n")
	if !strings.HasPrefix(trimmed, "(") {
		return rest
	}
	offset := len(rest) - len(trimmed)
	depth := 0
	for i := offset; i < len(rest); i++ {
		switch rest[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return rest[i+1:]
			}
		}
	}
	return nil
}
