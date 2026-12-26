package schemadebt_test

import (
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/lint/rule"
	"github.com/squitoey/atlas/internal/lint/schemadebt"
	"github.com/squitoey/atlas/internal/migration"
	"github.com/squitoey/atlas/internal/schema"
)

func repo(debt string, migrations ...string) []rule.File {
	files := make([]rule.File, 0, 2+len(migrations))
	files = append(files,
		rule.File{Path: migration.ConfigPath, Src: []byte("path db/*.sql\nversion ^V(\\d+)__\n")},
		rule.File{Path: schema.DebtPath, Src: []byte(debt)},
	)
	for i, m := range migrations {
		files = append(files, rule.File{Path: "db/V" + string(rune('1'+i)) + "__m.sql", Src: []byte(m)})
	}
	return files
}

const twoAddressTables = "CREATE TABLE shipping_addresses (id INT); CREATE TABLE customer_address (id INT); CREATE TABLE shoppers (id INT);"

func TestFailsWhenTheDebtRisesAboveTheTotal(t *testing.T) {
	findings := schemadebt.Rule{}.CheckRepo(repo("total 0\n\ngroup address: shipping_addresses customer_address\n", twoAddressTables))
	if len(findings) != 1 || findings[0].Notice || findings[0].Rule != schemadebt.ID || findings[0].Line != 1 {
		t.Fatalf("findings %+v, want one failing schema-debt finding on the total line", findings)
	}
	if !strings.Contains(findings[0].Message, "schema debt is 1, above the allowed total 0") {
		t.Fatalf("message %q", findings[0].Message)
	}
}

func TestPassesAtTheTotal(t *testing.T) {
	if findings := (schemadebt.Rule{}).CheckRepo(repo("total 1\ngroup address: shipping_addresses customer_address\n", twoAddressTables)); len(findings) != 0 {
		t.Fatalf("findings %+v, want none", findings)
	}
}

func TestSaysTheTotalCanShrinkWhenATableInAGroupWasDropped(t *testing.T) {
	findings := schemadebt.Rule{}.CheckRepo(repo("total 1\ngroup address: shipping_addresses customer_address\n",
		twoAddressTables, "DROP TABLE customer_address;"))
	if len(findings) != 1 || !findings[0].Notice || findings[0].Message != "schema-debt can shrink: total 0" {
		t.Fatalf("findings %+v, want one shrink notice", findings)
	}
}

func TestIsSilentWithoutADebtFile(t *testing.T) {
	files := []rule.File{{Path: "db/V1__m.sql", Src: []byte(twoAddressTables)}}
	if findings := (schemadebt.Rule{}).CheckRepo(files); len(findings) != 0 {
		t.Fatalf("findings %+v, want none", findings)
	}
}

func TestFailsOnADebtFileItCannotCheck(t *testing.T) {
	for name, files := range map[string][]rule.File{
		"no total":      repo("group a: x y\n"),
		"no migrations": {{Path: schema.DebtPath, Src: []byte("total 0\n")}},
		"bad config":    {{Path: schema.DebtPath, Src: []byte("total 0\n")}, {Path: migration.ConfigPath, Src: []byte("path x\n")}},
	} {
		findings := schemadebt.Rule{}.CheckRepo(files)
		if len(findings) != 1 || findings[0].Notice {
			t.Errorf("%s: findings %+v, want one failing finding", name, findings)
		}
	}
}
