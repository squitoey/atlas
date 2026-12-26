package schema

import (
	"strings"
)

type kind int

const (
	word kind = iota
	quotedName
	punct
	literal
)

type token struct {
	kind kind
	text string
}

func (t token) is(keyword string) bool {
	return t.kind == word && strings.EqualFold(t.text, keyword)
}

func (t token) isPunct(p string) bool {
	return t.kind == punct && t.text == p
}

func (t token) name() bool {
	return t.kind == word || t.kind == quotedName
}

func lex(sql string) []token {
	var tokens []token
	i := 0
	for i < len(sql) {
		c := sql[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case strings.HasPrefix(sql[i:], "--"):
			i = skipLine(sql, i)
		case strings.HasPrefix(sql[i:], "/*"):
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				return tokens
			}
			i += end + 4
		case c == '\'':
			i = skipString(sql, i)
			tokens = append(tokens, token{kind: literal})
		case c == '"' || c == '`' || c == '[':
			closer := c
			if c == '[' {
				closer = ']'
			}
			end := strings.IndexByte(sql[i+1:], closer)
			if end < 0 {
				end = len(sql) - i - 1
			}
			tokens = append(tokens, token{kind: quotedName, text: sql[i+1 : i+1+end]})
			i += end + 2
		case c == '$':
			next, ok := skipDollar(sql, i)
			if ok {
				tokens = append(tokens, token{kind: literal})
				i = next
				continue
			}
			tokens = append(tokens, token{kind: punct, text: "$"})
			i++
		case wordByte(c):
			start := i
			for i < len(sql) && (wordByte(sql[i]) || sql[i] == '$') {
				i++
			}
			tokens = append(tokens, token{kind: word, text: sql[start:i]})
		default:
			tokens = append(tokens, token{kind: punct, text: string(c)})
			i++
		}
	}
	return tokens
}

func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func skipString(sql string, i int) int {
	i++
	for i < len(sql) {
		switch {
		case sql[i] == '\\':
			i += 2
			continue
		case sql[i] == '\'' && i+1 < len(sql) && sql[i+1] == '\'':
			i += 2
			continue
		case sql[i] == '\'':
			return i + 1
		}
		i++
	}
	return len(sql)
}

func skipDollar(sql string, i int) (int, bool) {
	end := strings.IndexByte(sql[i+1:], '$')
	if end < 0 {
		return 0, false
	}
	tag := sql[i : i+end+2]
	for _, c := range []byte(tag[1 : len(tag)-1]) {
		if !wordByte(c) {
			return 0, false
		}
	}
	end2 := strings.Index(sql[i+len(tag):], tag)
	if end2 < 0 {
		return 0, false
	}
	return i + len(tag) + end2 + len(tag), true
}
