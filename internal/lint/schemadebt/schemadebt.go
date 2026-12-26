package schemadebt

import (
	"fmt"

	"github.com/squitoey/atlas/internal/lint/rule"
	"github.com/squitoey/atlas/internal/migration"
	"github.com/squitoey/atlas/internal/schema"
)

const ID = "schema-debt"

type Rule struct{}

func (Rule) CheckRepo(files []rule.File) []rule.Finding {
	byPath := map[string]string{}
	for _, f := range files {
		if !f.Symlink {
			byPath[f.Path] = string(f.Src)
		}
	}
	body, ok := byPath[schema.DebtPath]
	if !ok {
		return nil
	}
	debt, err := schema.ParseDebt(body)
	if err != nil {
		return []rule.Finding{finding(1, err.Error())}
	}
	configBody, ok := byPath[migration.ConfigPath]
	if !ok {
		return []rule.Finding{finding(debt.TotalLine, schema.DebtPath+" needs "+migration.ConfigPath+" to find the migrations that build the schema")}
	}
	config, err := migration.Parse(configBody)
	if err != nil {
		return []rule.Finding{finding(debt.TotalLine, err.Error())}
	}
	current := debt.Current(config.Schema(byPath))
	switch {
	case current > debt.Total:
		return []rule.Finding{finding(debt.TotalLine, fmt.Sprintf("schema debt is %d, above the allowed total %d; tables that model one concept more than once may only shrink, never grow", current, debt.Total))}
	case current < debt.Total:
		f := finding(debt.TotalLine, fmt.Sprintf("schema-debt can shrink: total %d", current))
		f.Notice = true
		return []rule.Finding{f}
	}
	return nil
}

func finding(line int, message string) rule.Finding {
	return rule.Finding{Path: schema.DebtPath, Line: line, Rule: ID, Message: message}
}
