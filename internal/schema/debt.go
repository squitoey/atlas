package schema

import (
	"fmt"
	"strconv"
	"strings"
)

const DebtPath = ".atlas/schema-debt"

type Debt struct {
	Total     int
	TotalLine int
	Groups    []Group
}

type Group struct {
	Name   string
	Tables []string
	Line   int
}

func ParseDebt(body string) (Debt, error) {
	var d Debt
	n := 0
	for line := range strings.Lines(body) {
		n++
		fields := strings.Fields(line)
		switch {
		case len(fields) == 0:
		case fields[0] == "total" && len(fields) == 2:
			if d.TotalLine != 0 {
				return Debt{}, fmt.Errorf("%s:%d: a second total line", DebtPath, n)
			}
			total, err := strconv.Atoi(fields[1])
			if err != nil || total < 0 {
				return Debt{}, fmt.Errorf("%s:%d: total takes a whole number, got %q", DebtPath, n, fields[1])
			}
			d.Total, d.TotalLine = total, n
		case fields[0] == "group" && len(fields) >= 3 && strings.HasSuffix(fields[1], ":") && len(fields[1]) > 1:
			tables := make([]string, 0, len(fields)-2)
			for _, t := range fields[2:] {
				tables = append(tables, strings.ToLower(t))
			}
			d.Groups = append(d.Groups, Group{Name: strings.TrimSuffix(fields[1], ":"), Tables: tables, Line: n})
		default:
			return Debt{}, fmt.Errorf("%s:%d: want `total <n>` or `group <name>: <table> <table> ...`", DebtPath, n)
		}
	}
	if d.TotalLine == 0 {
		return Debt{}, fmt.Errorf("%s: no `total <n>` line; it is the most debt allowed", DebtPath)
	}
	return d, nil
}

func (d Debt) Current(s *Schema) int {
	total := 0
	for _, g := range d.Groups {
		existing := 0
		for _, t := range g.Tables {
			if _, ok := s.Table(t); ok {
				existing++
			}
		}
		total += max(existing-1, 0)
	}
	return total
}

func (d Debt) GroupOf(table string) (string, bool) {
	table = strings.ToLower(table)
	for _, g := range d.Groups {
		for _, t := range g.Tables {
			if t == table {
				return g.Name, true
			}
		}
	}
	return "", false
}
