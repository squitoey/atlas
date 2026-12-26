package schema_test

import (
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/schema"
)

const baseSQL = `
CREATE TABLE customers (id INT, email TEXT, display_name TEXT);
CREATE TABLE shipping_addresses (id INT, customer_id INT REFERENCES customers(id), street TEXT, city TEXT, postal_code TEXT, country TEXT);
CREATE TABLE products (id INT, title TEXT, price INT);
CREATE TABLE invoices (id INT, customer_id INT REFERENCES customers(id), total INT, created_at TIMESTAMP);
`

func TestCensusRanksANearDuplicateTableFirstAndAboveTheThreshold(t *testing.T) {
	base := build(t, sqlFile(baseSQL))
	head := build(t, sqlFile(baseSQL+
		"CREATE TABLE customer_address (id INT, customer_id INT REFERENCES customers(id), street TEXT, city TEXT, postal_code TEXT);"))
	census := schema.TakeCensus(base, head, nil)
	if len(census.Subjects) != 1 {
		t.Fatalf("subjects %+v, want one new table", census.Subjects)
	}
	matches := census.Subjects[0].Matches
	if len(matches) == 0 || matches[0].Table != "shipping_addresses" {
		t.Fatalf("matches %+v, want shipping_addresses first", matches)
	}
	if matches[0].Score < schema.CloseMatch {
		t.Fatalf("near duplicate scored %.2f, below the close threshold %.2f", matches[0].Score, schema.CloseMatch)
	}
	for _, m := range matches[1:] {
		if m.Score >= schema.CloseMatch {
			t.Fatalf("unrelated table %s scored %.2f, at or above the close threshold", m.Table, m.Score)
		}
	}
}

func TestCensusScoresAnUnrelatedTableBelowTheThreshold(t *testing.T) {
	base := build(t, sqlFile(baseSQL))
	head := build(t, sqlFile(baseSQL+"CREATE TABLE webhook_deliveries (id INT, url TEXT, attempt INT);"))
	census := schema.TakeCensus(base, head, nil)
	for _, m := range census.Subjects[0].Matches {
		if m.Score >= schema.CloseMatch {
			t.Fatalf("%s scored %.2f against an unrelated new table", m.Table, m.Score)
		}
	}
}

func TestCensusListsNewColumnsAgainstTablesThatAlreadyHoldThem(t *testing.T) {
	base := build(t, sqlFile(baseSQL))
	head := build(t, sqlFile(baseSQL+"ALTER TABLE invoices ADD COLUMN shipping_city TEXT;"))
	census := schema.TakeCensus(base, head, nil)
	if len(census.Subjects) != 1 || census.Subjects[0].Column != "shipping_city" {
		t.Fatalf("subjects %+v, want the new column", census.Subjects)
	}
	if top := census.Subjects[0].Matches[0]; top.Table != "shipping_addresses" || top.Score < schema.CloseMatch {
		t.Fatalf("top match %+v, want shipping_addresses as a close match", top)
	}
}

func TestCensusFlagsGlossaryTermsByHeadingOrBold(t *testing.T) {
	glossary := schema.ParseGlossary("# Glossary\n\n## Gift card\n\nA **Store credit** is money held for a customer.\n**Unrelated**\n")
	base := build(t, sqlFile(baseSQL))
	head := build(t, sqlFile(baseSQL+"CREATE TABLE gift_cards (code TEXT);\nCREATE TABLE store_credits (amount INT);"))
	census := schema.TakeCensus(base, head, glossary)
	census.GlossaryPath = "docs/glossary.md"
	found := map[string]string{}
	for _, s := range census.Subjects {
		terms := make([]string, 0, len(s.Terms))
		for _, term := range s.Terms {
			terms = append(terms, term.Text)
		}
		found[s.Table.Name] = strings.Join(terms, ",")
	}
	if found["gift_cards"] != "Gift card" || found["store_credits"] != "Store credit" {
		t.Fatalf("terms %v, want Gift card and Store credit", found)
	}
	var out strings.Builder
	if err := census.Markdown(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "- **Gift card** (docs/glossary.md:3)") {
		t.Fatalf("report does not cite the glossary line:\n%s", out.String())
	}
}

func TestCensusReportShowsTopMatchesWithScoreAndReason(t *testing.T) {
	base := build(t, sqlFile(baseSQL))
	head := build(t, sqlFile(baseSQL+"CREATE TABLE customer_address (customer_id INT REFERENCES customers(id), street TEXT, city TEXT);"))
	var out strings.Builder
	if err := schema.TakeCensus(base, head, nil).Markdown(&out); err != nil {
		t.Fatal(err)
	}
	report := out.String()
	for _, want := range []string{
		"## New table `customer_address`",
		"References: customers",
		"| `shipping_addresses` | yes | name tokens",
		"columns 3 of 3 shared (city, customer_id, street)",
		"same foreign key targets (customers)",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
	if rows := strings.Count(report, "\n| 0."); rows > schema.TopMatches {
		t.Errorf("report lists %d matches, want at most %d", rows, schema.TopMatches)
	}
}

func TestCensusOfAnUnchangedSchemaSaysSo(t *testing.T) {
	s := build(t, sqlFile(baseSQL))
	var out strings.Builder
	if err := schema.TakeCensus(s, s, nil).Markdown(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "adds no tables or columns") {
		t.Fatalf("report %q", out.String())
	}
}

func TestDebtCountsTablesBeyondTheFirstInEachGroup(t *testing.T) {
	debt, err := schema.ParseDebt("total 2\ngroup address: shipping_addresses customer_address billing_address\ngroup person: customers shoppers\n")
	if err != nil {
		t.Fatal(err)
	}
	s := build(t, sqlFile(baseSQL+"CREATE TABLE customer_address (id INT);"))
	if got := debt.Current(s); got != 1 {
		t.Fatalf("current %d, want 1", got)
	}
	if group, ok := debt.GroupOf("customer_address"); !ok || group != "address" {
		t.Fatalf("group %q %v", group, ok)
	}
}

func TestDebtRefusesAFileWithoutATotalOrWithABadLine(t *testing.T) {
	for _, body := range []string{"group a: x y\n", "total many\n", "total 1\ngroup x y\n", "total 1\ntotal 2\n"} {
		if _, err := schema.ParseDebt(body); err == nil {
			t.Errorf("%q parsed, want an error", body)
		}
	}
}
