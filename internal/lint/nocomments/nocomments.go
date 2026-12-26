package nocomments

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"

	"github.com/squitoey/atlas/internal/lint/clike"
	"github.com/squitoey/atlas/internal/lint/rule"
)

const (
	ID      = "no-comments"
	Message = "comments drift from the code they describe; say it in names, and put the why in a test name or commit message"
)

var (
	generated  = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)
	directives = []string{"//go:", "//nolint", "//line ", "// +build"}
	legal      = []string{"SPDX-License-Identifier", "Copyright"}
)

type Rule struct{}

func (Rule) Check(f rule.File) []rule.Finding {
	if f.Symlink {
		return nil
	}
	if lang, ok := clike.LangOf(f.Path); ok {
		return checkClike(f, lang)
	}
	if !strings.HasSuffix(f.Path, ".go") {
		return nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, f.Path, f.Src, parser.ParseComments)
	if err != nil {
		return []rule.Finding{{Path: f.Path, Line: 1, Rule: ID, Message: "file does not parse: " + err.Error()}}
	}
	var findings []rule.Finding
	for _, group := range file.Comments {
		if group.Pos() < file.Package && (isLegal(group) || ast.IsGenerated(file)) {
			continue
		}
		for _, c := range group.List {
			if !allowed(c.Text) {
				findings = append(findings, rule.Finding{Path: f.Path, Line: fset.Position(c.Pos()).Line, Rule: ID, Message: Message})
				break
			}
		}
	}
	return findings
}

func allowed(text string) bool {
	if generated.MatchString(text) {
		return true
	}
	for _, prefix := range directives {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func isLegal(group *ast.CommentGroup) bool {
	text := group.Text()
	for _, marker := range legal {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}
