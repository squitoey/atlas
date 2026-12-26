package schema

import (
	"path"
	"strings"
)

func SQLOf(name, body string) string {
	if strings.EqualFold(path.Ext(name), ".sql") {
		return body
	}
	return literals(body, commentStyle(name))
}

type comments struct {
	slash bool
	hash  bool
}

func commentStyle(name string) comments {
	switch strings.ToLower(path.Ext(name)) {
	case ".py", ".rb", ".sh", ".pl", ".yml", ".yaml", ".toml", ".r":
		return comments{hash: true}
	}
	return comments{slash: true}
}

func literals(src string, style comments) string {
	var out strings.Builder
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case style.slash && strings.HasPrefix(src[i:], "//"):
			i = skipLine(src, i)
		case style.slash && strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return out.String()
			}
			i += end + 4
		case style.hash && c == '#':
			i = skipLine(src, i)
		case strings.HasPrefix(src[i:], `"""`), strings.HasPrefix(src[i:], `'''`):
			delim := src[i : i+3]
			end := strings.Index(src[i+3:], delim)
			if end < 0 {
				end = len(src) - i - 3
			}
			appendLiteral(&out, unescape(src[i+3:i+3+end]))
			i += 3 + end + 3
		case c == '"' || c == '\'' || c == '`':
			text, next := quoted(src, i, c)
			appendLiteral(&out, text)
			i = next
		default:
			i++
		}
	}
	return out.String()
}

func skipLine(src string, i int) int {
	end := strings.IndexByte(src[i:], '\n')
	if end < 0 {
		return len(src)
	}
	return i + end + 1
}

func quoted(src string, start int, quote byte) (string, int) {
	var text strings.Builder
	i := start + 1
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\\' && i+1 < len(src):
			text.WriteString(escaped(src[i+1]))
			i += 2
			continue
		case c == quote:
			return text.String(), i + 1
		case c == '\n' && quote != '`':
			return text.String(), i + 1
		}
		text.WriteByte(c)
		i++
	}
	return text.String(), i
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var text strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			text.WriteString(escaped(s[i+1]))
			i++
			continue
		}
		text.WriteByte(s[i])
	}
	return text.String()
}

func escaped(c byte) string {
	switch c {
	case 'n', 't', 'r':
		return " "
	}
	return string(c)
}

func appendLiteral(out *strings.Builder, text string) {
	out.WriteString(text)
	out.WriteByte(' ')
}
