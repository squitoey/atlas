package clike

import (
	"bytes"
	"path"
	"regexp"
	"sort"
	"strings"
)

type Lang int

const (
	TypeScript Lang = iota
	Java
)

type Comment struct {
	Text  string
	Start int
	End   int
	Line  int
}

type Source struct {
	Comments  []Comment
	Code      []byte
	Bare      []byte
	FirstCode int
	lines     []int
}

var extensions = map[string]Lang{
	".ts":   TypeScript,
	".tsx":  TypeScript,
	".mts":  TypeScript,
	".cts":  TypeScript,
	".js":   TypeScript,
	".jsx":  TypeScript,
	".mjs":  TypeScript,
	".cjs":  TypeScript,
	".java": Java,
}

func LangOf(p string) (Lang, bool) {
	lang, ok := extensions[strings.ToLower(path.Ext(p))]
	return lang, ok
}

func IsTypeScript(p string) bool {
	ext := strings.ToLower(path.Ext(p))
	return ext == ".ts" || ext == ".tsx" || ext == ".mts" || ext == ".cts"
}

func (s *Source) Line(offset int) int {
	return sort.SearchInts(s.lines, offset+1)
}

func (s *Source) Header() []Comment {
	var header []Comment
	for _, c := range s.Comments {
		if s.FirstCode >= 0 && c.Start > s.FirstCode {
			break
		}
		header = append(header, c)
	}
	return header
}

var (
	generatedWord = regexp.MustCompile(`(?i)\bgenerated\b`)
	doNotEdit     = regexp.MustCompile(`(?i)\bdo not edit\b`)
)

func (s *Source) Generated() bool {
	for _, c := range s.Header() {
		if generatedWord.MatchString(c.Text) && doNotEdit.MatchString(c.Text) {
			return true
		}
	}
	return false
}

func Deprecation(text string) (reason string, ok bool) {
	if !strings.HasPrefix(text, "/**") || !strings.HasSuffix(text, "*/") || len(text) < 5 {
		return "", false
	}
	var words []string
	for line := range strings.Lines(text[3 : len(text)-2]) {
		words = append(words, strings.Fields(strings.TrimLeft(strings.TrimSpace(line), "*"))...)
	}
	if len(words) == 0 || words[0] != "@deprecated" {
		return "", false
	}
	return strings.Join(words[1:], " "), true
}

func Scan(src []byte, lang Lang) *Source {
	s := &scanner{
		src:  src,
		lang: lang,
		out: &Source{
			Code:      bytes.Clone(src),
			Bare:      bytes.Clone(src),
			FirstCode: -1,
			lines:     lineStarts(src),
		},
		regexOK: true,
	}
	if lang == TypeScript && bytes.HasPrefix(src, []byte("#!")) {
		s.i = lineEnd(src, 0)
	}
	s.code(false)
	return s.out
}

func lineStarts(src []byte) []int {
	starts := []int{0}
	for i, b := range src {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func lineEnd(src []byte, from int) int {
	if n := bytes.IndexByte(src[from:], '\n'); n >= 0 {
		return from + n
	}
	return len(src)
}

type scanner struct {
	src     []byte
	lang    Lang
	i       int
	out     *Source
	regexOK bool
}

var regexAfterWord = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true, "of": true, "new": true,
	"delete": true, "void": true, "throw": true, "case": true, "do": true, "else": true,
	"yield": true, "await": true,
}

func (s *scanner) code(inBraces bool) {
	depth := 0
	for s.i < len(s.src) {
		c := s.src[s.i]
		switch {
		case c == '/' && s.peek(1) == '/':
			s.comment(lineEnd(s.src, s.i))
			continue
		case c == '/' && s.peek(1) == '*':
			end := bytes.Index(s.src[s.i+2:], []byte("*/"))
			if end < 0 {
				s.comment(len(s.src))
			} else {
				s.comment(s.i + 2 + end + 2)
			}
			continue
		case isSpace(c):
			s.i++
			continue
		}
		if s.out.FirstCode < 0 {
			s.out.FirstCode = s.i
		}
		switch {
		case s.lang == Java && c == '"' && s.peek(1) == '"' && s.peek(2) == '"':
			s.textBlock()
		case c == '"' || c == '\'':
			s.quoted(c)
		case s.lang == TypeScript && c == '`':
			s.template()
		case s.lang == TypeScript && c == '/' && s.regexOK && s.regex():
		case c == '{':
			depth++
			s.punct()
		case c == '}':
			if inBraces && depth == 0 {
				return
			}
			depth--
			s.punct()
			s.regexOK = false
		case isWord(c):
			start := s.i
			for s.i < len(s.src) && isWord(s.src[s.i]) {
				s.i++
			}
			s.regexOK = regexAfterWord[string(s.src[start:s.i])]
		case c == ')' || c == ']' || c == '<':
			s.punct()
			s.regexOK = false
		default:
			s.punct()
		}
	}
}

func (s *scanner) punct() {
	s.i++
	s.regexOK = true
}

func (s *scanner) peek(n int) byte {
	if s.i+n < len(s.src) {
		return s.src[s.i+n]
	}
	return 0
}

func (s *scanner) comment(end int) {
	start := s.i
	s.out.Comments = append(s.out.Comments, Comment{
		Text:  string(s.src[start:end]),
		Start: start,
		End:   end,
		Line:  s.out.Line(start),
	})
	blank(s.out.Code, start, end)
	blank(s.out.Bare, start, end)
	s.i = end
}

func (s *scanner) quoted(q byte) {
	start := s.i
	s.i++
	for s.i < len(s.src) {
		c := s.src[s.i]
		switch c {
		case '\\':
			s.i += 2
			continue
		case '\n':
			blank(s.out.Bare, start+1, s.i)
			s.regexOK = false
			return
		case q:
			blank(s.out.Bare, start+1, s.i)
			s.i++
			s.regexOK = false
			return
		}
		s.i++
	}
	s.i = min(s.i, len(s.src))
	blank(s.out.Bare, start+1, s.i)
	s.regexOK = false
}

func (s *scanner) textBlock() {
	start := s.i + 3
	s.i = start
	for s.i < len(s.src) {
		if s.src[s.i] == '\\' {
			s.i += 2
			continue
		}
		if bytes.HasPrefix(s.src[s.i:], []byte(`"""`)) {
			blank(s.out.Bare, start, s.i)
			s.i += 3
			s.regexOK = false
			return
		}
		s.i++
	}
	s.i = min(s.i, len(s.src))
	blank(s.out.Bare, start, s.i)
}

func (s *scanner) template() {
	s.i++
	start := s.i
	for s.i < len(s.src) {
		c := s.src[s.i]
		switch {
		case c == '\\':
			s.i += 2
			continue
		case c == '`':
			blank(s.out.Bare, start, s.i)
			s.i++
			s.regexOK = false
			return
		case c == '$' && s.peek(1) == '{':
			blank(s.out.Bare, start, s.i)
			s.i += 2
			s.regexOK = true
			s.code(true)
			s.i++
			start = s.i
			continue
		}
		s.i++
	}
	s.i = min(s.i, len(s.src))
	blank(s.out.Bare, start, s.i)
}

func (s *scanner) regex() bool {
	j := s.i + 1
	inClass := false
	for j < len(s.src) {
		c := s.src[j]
		switch {
		case c == '\n':
			return false
		case c == '\\':
			j += 2
			continue
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			blank(s.out.Bare, s.i+1, j)
			j++
			for j < len(s.src) && isWord(s.src[j]) {
				j++
			}
			s.i = j
			s.regexOK = false
			return true
		}
		j++
	}
	return false
}

func blank(buf []byte, from, to int) {
	for k := from; k < to && k < len(buf); k++ {
		if buf[k] != '\n' {
			buf[k] = ' '
		}
	}
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

func isWord(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
