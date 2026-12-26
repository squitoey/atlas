package claims

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const EvidenceConfig = ".atlas/evidence"

type Pattern struct {
	ID        string
	NeedsVerb bool
	re        *regexp.Regexp
}

func breadth(id, expr string) Pattern {
	return Pattern{ID: id, re: word(expr)}
}

func withVerb(id, expr string) Pattern {
	return Pattern{ID: id, NeedsVerb: true, re: word(expr)}
}

func word(expr string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b` + expr + `\b`)
}

type Verb struct {
	ID string
	re *regexp.Regexp
}

func verb(id, expr string) Verb {
	return Verb{ID: id, re: word(expr)}
}

var SupportVerbs = []Verb{
	verb("supports", `support(s|ed|ing)?`),
	verb("works", `work(s|ed|ing)?`),
	verb("handles", `handl(e|es|ed|ing)`),
	verb("covers", `cover(s|ed|ing)?`),
	verb("renders", `render(s|ed|ing)?`),
	verb("applies", `appl(y|ies|ied|ying)`),
	verb("available", `available`),
	verb("compatible", `compatible`),
}

var Patterns = []Pattern{
	breadth("supports-all", `supports?\s+all`),
	breadth("works-for-all", `works?\s+for\s+all`),
	breadth("works-for-every", `works?\s+for\s+every`),
	withVerb("every-noun", `every\s+\w+`),
	withVerb("all-noun-types", `all\s+\w+\s+types`),
	withVerb("any-noun", `any\s+\w+`),
	breadth("everywhere", `everywhere`),
	breadth("all-flows", `all\s+flows`),
	breadth("no-matter-which", `no\s+matter\s+which`),
	breadth("in-every-case", `in\s+every\s+case`),
}

type Finding struct {
	Line    int
	Phrase  string
	Pattern string
}

type Options struct {
	Root        string
	EvidenceDir string
}

func LoadEvidenceDir(root string) (string, error) {
	body, err := os.ReadFile(filepath.Join(root, EvidenceConfig))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var dirs []string
	for l := range strings.Lines(string(body)) {
		if d := strings.TrimSpace(l); d != "" {
			dirs = append(dirs, d)
		}
	}
	switch len(dirs) {
	case 0:
		return "", nil
	case 1:
	default:
		return "", fmt.Errorf("%s names %d paths; it takes one evidence folder", EvidenceConfig, len(dirs))
	}
	dir := path.Clean(strings.TrimPrefix(dirs[0], "./"))
	if path.IsAbs(dir) || dir == "." || dir == ".." || strings.HasPrefix(dir, "../") {
		return "", fmt.Errorf("%s must name a folder inside the repository, got %q", EvidenceConfig, dirs[0])
	}
	return dir, nil
}

func Check(src []byte, opt Options) []Finding {
	units := parse(string(src))
	var out []Finding
	for i, u := range units {
		if u.kind == fence {
			continue
		}
		found := matches(u)
		if len(found) == 0 || opt.backed(units, i) {
			continue
		}
		out = append(out, found...)
	}
	return out
}

type kind int

const (
	para kind = iota
	item
	row
	heading
	fence
)

type line struct {
	n    int
	text string
}

type unit struct {
	kind   kind
	indent int
	lines  []line
}

var (
	itemRe    = regexp.MustCompile(`^\s*([-*+]|\d{1,9}[.)])(\s|$)`)
	headingRe = regexp.MustCompile(`^ {0,3}#{1,6}(\s|$)`)
	codeRe    = regexp.MustCompile("`[^`]+`")
	linkRe    = regexp.MustCompile(`\]\(\s*([^)\s]+)(?:\s+"[^"]*")?\s*\)`)
	extRe     = regexp.MustCompile(`\.[A-Za-z0-9]+$`)
	sepCellRe = regexp.MustCompile(`^\s*:?-+:?\s*$`)
)

func parse(src string) []unit {
	var units []unit
	blank := true
	var fenceMark string
	for i, raw := range strings.Split(src, "\n") {
		text := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(text)
		if fenceMark != "" {
			if strings.HasPrefix(trimmed, fenceMark) && strings.Trim(trimmed, fenceMark[:1]) == "" {
				fenceMark = ""
			}
			continue
		}
		if mark := opensFence(trimmed); mark != "" {
			fenceMark = mark
			units = append(units, unit{kind: fence})
			blank = false
			continue
		}
		if trimmed == "" {
			blank = true
			continue
		}
		l := line{n: i + 1, text: text}
		k := classify(text)
		if k == para && len(units) > 0 {
			last := &units[len(units)-1]
			if (last.kind == para && !blank) || (last.kind == item && (!blank || indentOf(text) > last.indent)) {
				last.lines = append(last.lines, l)
				blank = false
				continue
			}
		}
		units = append(units, unit{kind: k, indent: indentOf(text), lines: []line{l}})
		blank = false
	}
	return units
}

func opensFence(trimmed string) string {
	for _, c := range []string{"`", "~"} {
		n := len(trimmed) - len(strings.TrimLeft(trimmed, c))
		if n >= 3 {
			return strings.Repeat(c, n)
		}
	}
	return ""
}

func classify(text string) kind {
	switch {
	case headingRe.MatchString(text):
		return heading
	case strings.HasPrefix(strings.TrimSpace(text), "|"):
		return row
	case itemRe.MatchString(text):
		return item
	}
	return para
}

func indentOf(text string) int {
	n := 0
	for _, r := range text {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func (u unit) joined() (string, []int) {
	var b strings.Builder
	starts := make([]int, 0, len(u.lines))
	for _, l := range u.lines {
		starts = append(starts, b.Len())
		b.WriteString(l.text)
		b.WriteByte(' ')
	}
	return b.String(), starts
}

type span struct {
	start, end int
	id         string
}

func sentence(text string, start, end int) string {
	from := 0
	for i := start - 1; i > 0; i-- {
		if endsSentence(text, i-1) {
			from = i
			break
		}
	}
	to := len(text)
	for i := end; i < len(text); i++ {
		if endsSentence(text, i) {
			to = i
			break
		}
	}
	return text[from:to]
}

func endsSentence(text string, i int) bool {
	if !strings.ContainsRune(".!?", rune(text[i])) {
		return false
	}
	return i+1 >= len(text) || text[i+1] == ' ' || text[i+1] == '\t'
}

func hasSupportVerb(s string) bool {
	for _, v := range SupportVerbs {
		if v.re.MatchString(s) {
			return true
		}
	}
	return false
}

func matches(u unit) []Finding {
	text, starts := u.joined()
	text = codeRe.ReplaceAllStringFunc(text, func(s string) string { return strings.Repeat(" ", len(s)) })
	var spans []span
	for _, p := range Patterns {
		for _, m := range p.re.FindAllStringIndex(text, -1) {
			if p.NeedsVerb && !hasSupportVerb(sentence(text, m[0], m[1])) {
				continue
			}
			spans = append(spans, span{m[0], m[1], p.ID})
		}
	}
	sort.SliceStable(spans, func(a, b int) bool {
		if spans[a].start != spans[b].start {
			return spans[a].start < spans[b].start
		}
		return spans[a].end > spans[b].end
	})
	var out []Finding
	end := -1
	for _, s := range spans {
		if s.start < end {
			continue
		}
		end = s.end
		idx := sort.Search(len(starts), func(i int) bool { return starts[i] > s.start }) - 1
		out = append(out, Finding{
			Line:    u.lines[idx].n,
			Phrase:  strings.Join(strings.Fields(text[s.start:s.end]), " "),
			Pattern: s.id,
		})
	}
	return out
}

func (o Options) backed(units []unit, i int) bool {
	cases := casesAfter(units, i)
	if len(cases) == 0 {
		return false
	}
	for _, c := range cases {
		text, _ := c.joined()
		if !o.hasEvidence(text) {
			return false
		}
	}
	return true
}

func casesAfter(units []unit, i int) []unit {
	u := units[i]
	j := i + 1
	var cases []unit
	if u.kind == item {
		for ; j < len(units) && units[j].kind == item && units[j].indent > u.indent; j++ {
			cases = append(cases, units[j])
		}
		return cases
	}
	if u.kind == row {
		for j < len(units) && units[j].kind == row {
			j++
		}
	}
	if j >= len(units) {
		return nil
	}
	switch units[j].kind {
	case item:
		indent := units[j].indent
		for ; j < len(units) && units[j].kind == item && units[j].indent >= indent; j++ {
			cases = append(cases, units[j])
		}
	case row:
		var rows []unit
		for ; j < len(units) && units[j].kind == row; j++ {
			rows = append(rows, units[j])
		}
		cases = dataRows(rows)
	case para, heading, fence:
	}
	return cases
}

func dataRows(rows []unit) []unit {
	var out []unit
	for k, r := range rows {
		if separator(r) || (k+1 < len(rows) && separator(rows[k+1])) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func separator(r unit) bool {
	cells := strings.Split(strings.Trim(strings.TrimSpace(r.lines[0].text), "|"), "|")
	for _, c := range cells {
		if !sepCellRe.MatchString(c) {
			return false
		}
	}
	return true
}

func (o Options) hasEvidence(text string) bool {
	for _, m := range linkRe.FindAllStringSubmatch(text, -1) {
		if isURL(m[1]) || o.pathOK(m[1], true) {
			return true
		}
	}
	rest := linkRe.ReplaceAllString(text, "] ")
	for _, m := range codeRe.FindAllString(rest, -1) {
		if p := strings.Trim(m, "` "); strings.Contains(p, "/") && (isURL(p) || o.pathOK(p, false)) {
			return true
		}
	}
	rest = codeRe.ReplaceAllString(rest, " ")
	for _, tok := range strings.Fields(rest) {
		tok = strings.Trim(tok, `()[]<>,;:.!?"'*_`)
		if isURL(tok) {
			return true
		}
		if strings.Contains(tok, "/") && (extRe.MatchString(tok) || strings.HasSuffix(tok, "/")) && o.pathOK(tok, false) {
			return true
		}
	}
	return false
}

func isURL(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}

func (o Options) pathOK(ref string, link bool) bool {
	if i := strings.IndexAny(ref, "#?"); i >= 0 {
		ref = ref[:i]
	}
	ref = strings.TrimPrefix(strings.TrimPrefix(ref, "./"), "/")
	if ref == "" || strings.Contains(ref, "://") {
		return false
	}
	clean := path.Clean(ref)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return false
	}
	if o.EvidenceDir == "" {
		return link || strings.Contains(clean, "/")
	}
	if clean != o.EvidenceDir && !strings.HasPrefix(clean, o.EvidenceDir+"/") {
		return false
	}
	_, err := os.Stat(filepath.Join(o.Root, filepath.FromSlash(clean)))
	return err == nil
}
