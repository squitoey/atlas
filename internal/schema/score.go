package schema

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

const CloseMatch = 0.5

var genericColumns = []string{
	"id", "created_at", "updated_at", "deleted_at", "created_on", "updated_on",
	"created", "updated", "created_by", "updated_by", "version",
}

type Match struct {
	Table  string
	Score  float64
	Reason string
}

func Tokens(name string) []string {
	var tokens []string
	for _, part := range strings.FieldsFunc(splitCamel(name), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) {
		if t := singular(part); !slices.Contains(tokens, t) {
			tokens = append(tokens, t)
		}
	}
	return tokens
}

func splitCamel(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func singular(word string) string {
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ies"):
		return word[:len(word)-3] + "y"
	case strings.HasSuffix(word, "sses"), strings.HasSuffix(word, "xes"),
		strings.HasSuffix(word, "ches"), strings.HasSuffix(word, "shes"):
		return word[:len(word)-2]
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") &&
		!strings.HasSuffix(word, "us") && !strings.HasSuffix(word, "is"):
		return word[:len(word)-1]
	}
	return word
}

func jaccard(a, b []string) (float64, []string) {
	var shared []string
	for _, x := range a {
		if slices.Contains(b, x) && !slices.Contains(shared, x) {
			shared = append(shared, x)
		}
	}
	union := len(a) + len(b) - len(shared)
	if union == 0 {
		return 0, nil
	}
	slices.Sort(shared)
	return float64(len(shared)) / float64(union), shared
}

func meaningfulColumns(t Table) []string {
	return slices.DeleteFunc(slices.Clone(t.Columns), func(c string) bool { return slices.Contains(genericColumns, c) })
}

func CompareTables(added, existing Table) Match {
	nameScore, sharedNames := jaccard(Tokens(added.Name), Tokens(existing.Name))
	addedCols, existingCols := meaningfulColumns(added), meaningfulColumns(existing)
	colScore, sharedCols := jaccard(addedCols, existingCols)
	refScore, sharedRefs := jaccard(added.Refs, existing.Refs)
	score := 0.4*nameScore + 0.4*colScore
	weight := 0.8
	if len(added.Refs) > 0 || len(existing.Refs) > 0 {
		score += 0.2 * refScore
		weight = 1
	}
	reasons := []string{fmt.Sprintf("name tokens %.2f", nameScore) + list(sharedNames)}
	reasons = append(reasons, fmt.Sprintf("columns %d of %d shared", len(sharedCols), len(addedCols))+list(sharedCols))
	if len(sharedRefs) > 0 {
		reasons = append(reasons, "same foreign key targets"+list(sharedRefs))
	}
	return Match{Table: existing.Name, Score: round(score / weight), Reason: strings.Join(reasons, "; ")}
}

func CompareColumn(column string, existing Table) Match {
	if slices.Contains(genericColumns, column) {
		return Match{Table: existing.Name}
	}
	tokens := Tokens(column)
	best, bestColumn := 0.0, ""
	for _, c := range existing.Columns {
		if slices.Contains(genericColumns, c) {
			continue
		}
		if s, _ := jaccard(tokens, Tokens(c)); s > best {
			best, bestColumn = s, c
		}
	}
	m := Match{Table: existing.Name, Score: round(best)}
	if bestColumn != "" {
		m.Reason = fmt.Sprintf("column `%s` shares name tokens %.2f", bestColumn, best)
	}
	tableTokens := Tokens(existing.Name)
	if len(tableTokens) > 0 && contains(tokens, tableTokens) && m.Score < 0.75 {
		m.Score = 0.75
		m.Reason = "the column name holds the table's name"
	}
	return m
}

func contains(set, subset []string) bool {
	for _, x := range subset {
		if !slices.Contains(set, x) {
			return false
		}
	}
	return true
}

func Rank(matches []Match, limit int) []Match {
	matches = slices.DeleteFunc(matches, func(m Match) bool { return m.Score <= 0 })
	slices.SortStableFunc(matches, func(a, b Match) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Table, b.Table))
	})
	return matches[:min(limit, len(matches))]
}

func list(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return " (" + strings.Join(items, ", ") + ")"
}

func round(x float64) float64 {
	return math.Round(x*100) / 100
}
