package nocomments

import (
	"strings"

	"github.com/squitoey/atlas/internal/lint/clike"
	"github.com/squitoey/atlas/internal/lint/rule"
)

const (
	TSIgnoreMessage          = "@ts-ignore hides every error on its line, including new ones; use @ts-expect-error, which fails once the error is gone"
	DeprecationReasonMessage = "a deprecation needs a reason: write /** @deprecated use <replacement> */ so callers know where to move"
)

var (
	rawDirectives = []string{"/// <reference ", "//# sourceMappingURL=", "//noinspection"}
	directiveBody = []string{
		"eslint-disable",
		"eslint-enable",
		"@ts-expect-error",
		"prettier-ignore",
		"biome-ignore",
		"noinspection",
		"CHECKSTYLE",
		"NOSONAR",
	}
)

func checkClike(f rule.File, lang clike.Lang) []rule.Finding {
	src := clike.Scan(f.Src, lang)
	header := allowedHeader(src, f.Src)
	var findings []rule.Finding
	for i, c := range src.Comments {
		if i < len(header) && header[i] {
			continue
		}
		if message, refused := judge(c.Text); refused {
			findings = append(findings, rule.Finding{Path: f.Path, Line: c.Line, Rule: ID, Message: message})
		}
	}
	return findings
}

func judge(text string) (string, bool) {
	for _, prefix := range rawDirectives {
		if strings.HasPrefix(text, prefix) {
			return "", false
		}
	}
	body := commentBody(text)
	for _, prefix := range directiveBody {
		if strings.HasPrefix(body, prefix) {
			return "", false
		}
	}
	if strings.HasPrefix(body, "@ts-ignore") {
		return TSIgnoreMessage, true
	}
	if reason, ok := clike.Deprecation(text); ok {
		if reason == "" {
			return DeprecationReasonMessage, true
		}
		return "", false
	}
	return Message, true
}

func commentBody(text string) string {
	if strings.HasPrefix(text, "/*") {
		text = strings.TrimSuffix(text[2:], "*/")
	} else {
		text = text[2:]
	}
	return strings.TrimSpace(text)
}

func allowedHeader(src *clike.Source, raw []byte) []bool {
	header := src.Header()
	allowed := make([]bool, len(header))
	if src.Generated() {
		for i := range allowed {
			allowed[i] = true
		}
		return allowed
	}
	for start := 0; start < len(header); {
		end := start + 1
		for end < len(header) && strings.Count(string(raw[header[end-1].End:header[end].Start]), "\n") <= 1 {
			end++
		}
		if groupIsLegal(header[start:end]) {
			for i := start; i < end; i++ {
				allowed[i] = true
			}
		}
		start = end
	}
	return allowed
}

func groupIsLegal(group []clike.Comment) bool {
	for _, c := range group {
		for _, marker := range legal {
			if strings.Contains(c.Text, marker) {
				return true
			}
		}
	}
	return false
}
