package schema

import (
	"regexp"
	"slices"
	"strings"
)

type Term struct {
	Text string
	Line int
}

var (
	headingTerm = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*\s*$`)
	boldTerm    = regexp.MustCompile(`\*\*([^*]+)\*\*`)
)

func ParseGlossary(body string) []Term {
	var terms []Term
	seen := map[string]bool{}
	add := func(text string, line int) {
		text = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), ":."))
		key := strings.ToLower(text)
		if text == "" || seen[key] || len(Tokens(text)) == 0 {
			return
		}
		seen[key] = true
		terms = append(terms, Term{Text: text, Line: line})
	}
	n := 0
	for line := range strings.Lines(body) {
		n++
		if m := headingTerm.FindStringSubmatch(strings.TrimRight(line, "\n")); m != nil {
			add(m[1], n)
		}
		for _, m := range boldTerm.FindAllStringSubmatch(line, -1) {
			add(m[1], n)
		}
	}
	return terms
}

func TermsFor(name string, terms []Term) []Term {
	tokens := Tokens(name)
	var found []Term
	for _, t := range terms {
		termTokens := Tokens(strings.ToLower(t.Text))
		score, _ := jaccard(tokens, termTokens)
		if score >= CloseMatch || contains(tokens, termTokens) {
			found = append(found, t)
		}
	}
	return slices.Clip(found)
}
