package schema

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

const TopMatches = 5

type Subject struct {
	Table   Table
	Column  string
	Matches []Match
	Terms   []Term
}

func (s Subject) Label() string {
	if s.Column != "" {
		return "column `" + s.Table.Name + "." + s.Column + "`"
	}
	return "table `" + s.Table.Name + "`"
}

type Census struct {
	Subjects     []Subject
	GlossaryPath string
}

func TakeCensus(base, head *Schema, glossary []Term) Census {
	var c Census
	existing := base.Tables()
	for _, t := range head.Tables() {
		before, ok := base.Table(t.Name)
		if !ok {
			matches := make([]Match, 0, len(existing))
			for _, e := range existing {
				matches = append(matches, CompareTables(t, e))
			}
			c.Subjects = append(c.Subjects, Subject{Table: t, Matches: Rank(matches, TopMatches), Terms: TermsFor(t.Name, glossary)})
			continue
		}
		for _, column := range t.Columns {
			if slices.Contains(before.Columns, column) {
				continue
			}
			var matches []Match
			for _, e := range existing {
				if e.Name != t.Name {
					matches = append(matches, CompareColumn(column, e))
				}
			}
			c.Subjects = append(c.Subjects, Subject{Table: t, Column: column, Matches: Rank(matches, TopMatches), Terms: TermsFor(column, glossary)})
		}
	}
	return c
}

func (c Census) Best(table string) (Match, bool) {
	for _, s := range c.Subjects {
		if s.Column == "" && s.Table.Name == table && len(s.Matches) > 0 {
			return s.Matches[0], true
		}
	}
	return Match{}, false
}

func (c Census) Markdown(w io.Writer) error {
	var b strings.Builder
	b.WriteString("# Migration census\n\n")
	if len(c.Subjects) == 0 {
		b.WriteString("This change adds no tables or columns.\n")
	} else {
		fmt.Fprintf(&b, "Each close match (score %.2f or more) needs a reason why the existing structure cannot hold the new data.\n", CloseMatch)
	}
	for _, s := range c.Subjects {
		fmt.Fprintf(&b, "\n## New %s\n\n", s.Label())
		if s.Column == "" {
			fmt.Fprintf(&b, "Columns: %s\n", orNone(s.Table.Columns))
			fmt.Fprintf(&b, "References: %s\n\n", orNone(s.Table.Refs))
		}
		if len(s.Matches) == 0 {
			b.WriteString("No existing table is close.\n")
		} else {
			b.WriteString("| Score | Existing table | Close | Reason |\n|---|---|---|---|\n")
			for _, m := range s.Matches {
				near := "no"
				if m.Score >= CloseMatch {
					near = "yes"
				}
				fmt.Fprintf(&b, "| %.2f | `%s` | %s | %s |\n", m.Score, m.Table, near, m.Reason)
			}
		}
		if len(s.Terms) > 0 {
			b.WriteString("\nGlossary terms:\n\n")
			for _, t := range s.Terms {
				fmt.Fprintf(&b, "- **%s** (%s:%d)\n", t.Text, c.GlossaryPath, t.Line)
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func orNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}
