package schema

import (
	"slices"
	"strings"
)

type Table struct {
	Name    string
	Columns []string
	Refs    []string
}

type Schema struct {
	tables map[string]*Table
}

type Source struct {
	Path string
	Body string
}

func New() *Schema {
	return &Schema{tables: map[string]*Table{}}
}

func Build(sources []Source) *Schema {
	s := New()
	for _, src := range sources {
		s.Apply(SQLOf(src.Path, src.Body))
	}
	return s
}

func (s *Schema) Table(name string) (Table, bool) {
	t, ok := s.tables[strings.ToLower(name)]
	if !ok {
		return Table{}, false
	}
	return *t, true
}

func (s *Schema) Tables() []Table {
	names := make([]string, 0, len(s.tables))
	for name := range s.tables {
		names = append(names, name)
	}
	slices.Sort(names)
	tables := make([]Table, 0, len(names))
	for _, name := range names {
		tables = append(tables, *s.tables[name])
	}
	return tables
}

func (s *Schema) Apply(sql string) {
	tokens := lex(sql)
	for i := range tokens {
		if !tokens[i].is("CREATE") && !startsAt(tokens, i) {
			continue
		}
		end := statementEnd(tokens, i+1)
		s.statement(tokens[i:end])
	}
}

func startsAt(tokens []token, i int) bool {
	if i+1 >= len(tokens) || !tokens[i+1].is("TABLE") {
		return false
	}
	return tokens[i].is("ALTER") || tokens[i].is("DROP") || tokens[i].is("RENAME")
}

func statementEnd(tokens []token, from int) int {
	depth := 0
	for i := from; i < len(tokens); i++ {
		t := tokens[i]
		switch {
		case t.isPunct("("):
			depth++
		case t.isPunct(")"):
			depth--
		case depth <= 0 && (t.isPunct(";") || t.is("CREATE") || startsAt(tokens, i)):
			return i
		}
	}
	return len(tokens)
}

func (s *Schema) statement(st []token) {
	switch {
	case st[0].is("CREATE"):
		s.create(st[1:])
	case st[0].is("ALTER"):
		s.alter(st[2:])
	case st[0].is("DROP"):
		s.drop(st[2:])
	case st[0].is("RENAME"):
		s.renameTables(st[2:])
	}
}

func (s *Schema) create(st []token) {
	i := 0
	for i < len(st) && (st[i].is("OR") || st[i].is("REPLACE") || st[i].is("TEMPORARY") || st[i].is("TEMP") ||
		st[i].is("GLOBAL") || st[i].is("LOCAL") || st[i].is("UNLOGGED")) {
		i++
	}
	if i >= len(st) || !st[i].is("TABLE") {
		return
	}
	i = skipWords(st, i+1, "IF", "NOT", "EXISTS")
	name, i := qualifiedName(st, i)
	if name == "" {
		return
	}
	t := &Table{Name: name}
	switch {
	case i < len(st) && st[i].isPunct("("):
		inner := group(st, i)
		for _, def := range splitCommas(inner) {
			t.definition(def)
		}
	case i < len(st) && st[i].is("LIKE"):
		if source, _ := qualifiedName(st, i+1); source != "" {
			if from, ok := s.tables[source]; ok {
				t.Columns = slices.Clone(from.Columns)
				t.Refs = slices.Clone(from.Refs)
			}
		}
	}
	s.tables[name] = t
}

func (s *Schema) alter(st []token) {
	i := skipWords(st, 0, "IF", "EXISTS")
	i = skipWords(st, i, "ONLY")
	name, i := qualifiedName(st, i)
	t, ok := s.tables[name]
	if !ok {
		return
	}
	for _, action := range splitCommas(st[i:]) {
		if renamed := s.alterAction(t, action); renamed != "" {
			s.rename(t.Name, renamed)
		}
	}
}

func (s *Schema) alterAction(t *Table, a []token) string {
	if len(a) == 0 {
		return ""
	}
	switch {
	case a[0].is("ADD"):
		rest := skipWords(a, 1, "COLUMN")
		rest = skipWords(a, rest, "IF", "NOT", "EXISTS")
		if rest < len(a) && a[rest].isPunct("(") {
			inner := group(a, rest)
			for _, def := range splitCommas(inner) {
				t.definition(def)
			}
			return ""
		}
		t.definition(a[rest:])
	case a[0].is("DROP"):
		if len(a) > 1 && constraintWord(a[1]) {
			return ""
		}
		rest := skipWords(a, 1, "COLUMN")
		rest = skipWords(a, rest, "IF", "EXISTS")
		if rest < len(a) && a[rest].name() {
			t.dropColumn(strings.ToLower(a[rest].text))
		}
	case a[0].is("RENAME"):
		return t.renameAction(a[1:])
	case a[0].is("CHANGE"):
		rest := skipWords(a, 1, "COLUMN")
		if rest+1 < len(a) && a[rest].name() && a[rest+1].name() {
			t.renameColumn(strings.ToLower(a[rest].text), strings.ToLower(a[rest+1].text))
		}
	}
	return ""
}

func (t *Table) renameAction(a []token) string {
	switch {
	case len(a) >= 2 && (a[0].is("TO") || a[0].is("AS")):
		name, _ := qualifiedName(a, 1)
		return name
	case len(a) >= 4 && a[0].is("COLUMN") && a[2].is("TO"):
		t.renameColumn(strings.ToLower(a[1].text), strings.ToLower(a[3].text))
	case len(a) >= 3 && a[0].name() && a[1].is("TO"):
		t.renameColumn(strings.ToLower(a[0].text), strings.ToLower(a[2].text))
	case len(a) >= 1 && a[0].name():
		name, _ := qualifiedName(a, 0)
		return name
	}
	return ""
}

func (s *Schema) drop(st []token) {
	i := skipWords(st, 0, "IF", "EXISTS")
	for _, part := range splitCommas(st[i:]) {
		if name, _ := qualifiedName(part, 0); name != "" {
			delete(s.tables, name)
		}
	}
}

func (s *Schema) renameTables(st []token) {
	for _, part := range splitCommas(st) {
		from, i := qualifiedName(part, 0)
		if i < len(part) && part[i].is("TO") {
			if to, _ := qualifiedName(part, i+1); from != "" && to != "" {
				s.rename(from, to)
			}
		}
	}
}

func (s *Schema) rename(from, to string) {
	t, ok := s.tables[from]
	if !ok || from == to {
		return
	}
	delete(s.tables, from)
	t.Name = to
	s.tables[to] = t
	for _, other := range s.tables {
		for i, ref := range other.Refs {
			if ref == from {
				other.Refs[i] = to
			}
		}
	}
}

func (t *Table) definition(def []token) {
	if len(def) == 0 {
		return
	}
	if def[0].kind == word && constraintWord(def[0]) {
		t.references(def)
		return
	}
	if def[0].is("LIKE") || !def[0].name() {
		return
	}
	column := strings.ToLower(def[0].text)
	if !slices.Contains(t.Columns, column) {
		t.Columns = append(t.Columns, column)
	}
	t.references(def[1:])
}

func (t *Table) references(def []token) {
	for i, tok := range def {
		if !tok.is("REFERENCES") {
			continue
		}
		if target, _ := qualifiedName(def, i+1); target != "" && !slices.Contains(t.Refs, target) {
			t.Refs = append(t.Refs, target)
		}
	}
}

func (t *Table) dropColumn(column string) {
	t.Columns = slices.DeleteFunc(t.Columns, func(c string) bool { return c == column })
}

func (t *Table) renameColumn(from, to string) {
	for i, c := range t.Columns {
		if c == from {
			t.Columns[i] = to
		}
	}
}

var constraintWords = []string{"CONSTRAINT", "PRIMARY", "UNIQUE", "KEY", "INDEX", "FOREIGN", "CHECK", "FULLTEXT", "SPATIAL", "EXCLUDE", "PERIOD"}

func constraintWord(t token) bool {
	if t.kind != word {
		return false
	}
	for _, w := range constraintWords {
		if t.is(w) {
			return true
		}
	}
	return false
}

func skipWords(st []token, i int, words ...string) int {
	for _, w := range words {
		if i < len(st) && st[i].is(w) {
			i++
		}
	}
	return i
}

func qualifiedName(st []token, i int) (string, int) {
	if i >= len(st) || !st[i].name() {
		return "", i
	}
	name := st[i].text
	i++
	for i+1 < len(st) && st[i].isPunct(".") && st[i+1].name() {
		name = st[i+1].text
		i += 2
	}
	return strings.ToLower(name), i
}

func group(st []token, open int) []token {
	depth := 0
	for i := open; i < len(st); i++ {
		switch {
		case st[i].isPunct("("):
			depth++
		case st[i].isPunct(")"):
			depth--
			if depth == 0 {
				return st[open+1 : i]
			}
		}
	}
	return st[open+1:]
}

func splitCommas(st []token) [][]token {
	var parts [][]token
	depth, start := 0, 0
	for i, t := range st {
		switch {
		case t.isPunct("("):
			depth++
		case t.isPunct(")"):
			depth--
		case t.isPunct(",") && depth == 0:
			parts = append(parts, st[start:i])
			start = i + 1
		}
	}
	return append(parts, st[start:])
}
