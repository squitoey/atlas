package migration_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/migration"
	"github.com/squitoey/atlas/internal/schema"
)

const config = `path db/migration/*.sql
path db/migration/**/*.java
test db/migration-tests/**
version ^V(\d+(?:_\d+)?)__
rollback (?m)^-- rollback
`

func gate(t *testing.T, changes []migration.Change, base, head map[string]string) *migration.Gate {
	t.Helper()
	c, err := migration.Parse(config)
	if err != nil {
		t.Fatal(err)
	}
	return &migration.Gate{Config: c, Changes: changes, BaseFiles: base, HeadFiles: head}
}

var baseFiles = map[string]string{
	"db/migration/V1__customers.sql": "CREATE TABLE customers (id INT, email TEXT);\n-- rollback\nDROP TABLE customers;",
	"db/migration/V2__addresses.sql": "CREATE TABLE shipping_addresses (id INT, customer_id INT REFERENCES customers(id), street TEXT, city TEXT, postal_code TEXT);\n-- rollback\n",
}

func with(files map[string]string, extra map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range files {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func refusals(t *testing.T, g *migration.Gate) []string {
	t.Helper()
	return g.Refusals(g.Census())
}

func wantOne(t *testing.T, got []string, contains string) {
	t.Helper()
	if len(got) != 1 || !strings.Contains(got[0], contains) {
		t.Fatalf("refusals %q, want one containing %q", got, contains)
	}
}

const newMigration = "db/migration/V3__orders.sql"

var newOrders = map[string]string{newMigration: "CREATE TABLE orders (id INT, total INT);\n-- rollback\nDROP TABLE orders;"}

func TestAMigrationThatShipsAloneInOrderWithARollbackPasses(t *testing.T) {
	g := gate(t, []migration.Change{
		{Status: 'A', Path: newMigration},
		{Status: 'A', Path: "db/migration-tests/OrdersTest.java"},
	}, baseFiles, with(baseFiles, newOrders))
	if !g.Touched() {
		t.Fatal("gate not touched by a new migration")
	}
	if got := refusals(t, g); len(got) != 0 {
		t.Fatalf("refusals %q, want none", got)
	}
}

func TestRefusesCodeShippedWithTheMigrationBecauseAMigrationShipsAlone(t *testing.T) {
	g := gate(t, []migration.Change{
		{Status: 'A', Path: newMigration},
		{Status: 'M', Path: "src/Orders.java"},
	}, baseFiles, with(baseFiles, newOrders))
	wantOne(t, refusals(t, g), "src/Orders.java is neither a migration nor a migration test")
}

func TestEvidenceFilesShipWithTheMigrationBecauseTheMergeGateReadsTheProsecutionAtTheHead(t *testing.T) {
	g := gate(t, []migration.Change{
		{Status: 'A', Path: newMigration},
		{Status: 'A', Path: "evidence/migration-prosecution.md"},
		{Status: 'A', Path: "evidence/migration-census.md"},
	}, baseFiles, with(baseFiles, newOrders))
	g.EvidenceDir = "evidence"
	if got := refusals(t, g); len(got) != 0 {
		t.Fatalf("refusals %q, want none", got)
	}
}

func TestAFileBesideTheEvidenceFolderStillCountsAsCode(t *testing.T) {
	g := gate(t, []migration.Change{
		{Status: 'A', Path: newMigration},
		{Status: 'A', Path: "evidence-notes.md"},
	}, baseFiles, with(baseFiles, newOrders))
	g.EvidenceDir = "evidence"
	wantOne(t, refusals(t, g), "evidence-notes.md is neither a migration nor a migration test")
}

func TestRefusesAVersionNotAboveTheBase(t *testing.T) {
	name := "db/migration/V2_0__orders.sql"
	g := gate(t, []migration.Change{{Status: 'A', Path: name}}, baseFiles,
		with(baseFiles, map[string]string{name: newOrders[newMigration]}))
	wantOne(t, refusals(t, g), "has version 2.0, not above the base's highest version 2 (db/migration/V2__addresses.sql)")
}

func TestRefusesTwoNewMigrationsThatShareAVersion(t *testing.T) {
	other := "db/migration/V3__invoices.sql"
	g := gate(t, []migration.Change{{Status: 'A', Path: other}, {Status: 'A', Path: newMigration}}, baseFiles,
		with(baseFiles, map[string]string{newMigration: newOrders[newMigration], other: "CREATE TABLE invoices (n INT);\n-- rollback\n"}))
	wantOne(t, refusals(t, g), "db/migration/V3__invoices.sql and db/migration/V3__orders.sql share version 3")
}

func TestRefusesANewMigrationWithoutAVersion(t *testing.T) {
	name := "db/migration/orders.sql"
	g := gate(t, []migration.Change{{Status: 'A', Path: name}}, baseFiles,
		with(baseFiles, map[string]string{name: newOrders[newMigration]}))
	wantOne(t, refusals(t, g), "db/migration/orders.sql has no version matching")
}

func TestRefusesANewMigrationWithoutTheConfiguredRollback(t *testing.T) {
	g := gate(t, []migration.Change{{Status: 'A', Path: newMigration}}, baseFiles,
		with(baseFiles, map[string]string{newMigration: "CREATE TABLE orders (id INT);"}))
	wantOne(t, refusals(t, g), "has no rollback matching")
}

func TestRefusesAChangeToAnExistingMigrationBecauseOnlyAdditionsAreAllowed(t *testing.T) {
	for _, status := range []byte{'M', 'D'} {
		g := gate(t, []migration.Change{{Status: status, Path: "db/migration/V1__customers.sql"}}, baseFiles, baseFiles)
		wantOne(t, refusals(t, g), "db/migration/V1__customers.sql changes an existing migration (status "+string(status)+")")
	}
}

func TestRefusesANewTableWhoseClosestMatchIsInADebtGroup(t *testing.T) {
	name := "db/migration/V3__customer_address.sql"
	head := with(baseFiles, map[string]string{name: "CREATE TABLE customer_address (id INT, customer_id INT REFERENCES customers(id), street TEXT, city TEXT, postal_code TEXT);\n-- rollback\n"})
	g := gate(t, []migration.Change{{Status: 'A', Path: name}}, baseFiles, head)
	if got := refusals(t, g); len(got) != 0 {
		t.Fatalf("refusals %q without a debt file, want none", got)
	}
	debt, err := schema.ParseDebt("total 0\ngroup address: shipping_addresses billing_address\n")
	if err != nil {
		t.Fatal(err)
	}
	g.Debt = &debt
	wantOne(t, refusals(t, g), "new table customer_address is closest to shipping_addresses (score")
	if got := refusals(t, g)[0]; !strings.Contains(got, "in schema-debt group address") {
		t.Fatalf("refusal %q does not name the group", got)
	}
}

func TestADebtGroupDoesNotRefuseANewTableThatIsNotCloseToIt(t *testing.T) {
	debt, err := schema.ParseDebt("total 0\ngroup address: shipping_addresses billing_address\n")
	if err != nil {
		t.Fatal(err)
	}
	g := gate(t, []migration.Change{{Status: 'A', Path: newMigration}}, baseFiles, with(baseFiles, newOrders))
	g.Debt = &debt
	if got := refusals(t, g); len(got) != 0 {
		t.Fatalf("refusals %q, want none", got)
	}
}

func TestATestOnlyChangeDoesNotTurnTheGateOn(t *testing.T) {
	g := gate(t, []migration.Change{{Status: 'M', Path: "db/migration-tests/OrdersTest.java"}, {Status: 'M', Path: "src/App.java"}}, baseFiles, baseFiles)
	if g.Touched() {
		t.Fatal("gate turned on without a migration path in the diff")
	}
}

func TestSchemaAppliesMigrationsInVersionOrderNotPathOrder(t *testing.T) {
	c, err := migration.Parse(config)
	if err != nil {
		t.Fatal(err)
	}
	s := c.Schema(map[string]string{
		"db/migration/V10__rename.sql": "ALTER TABLE a RENAME TO b;",
		"db/migration/V9__create.sql":  "CREATE TABLE a (id INT);",
		"src/V1__other.sql":            "CREATE TABLE ignored (id INT);",
	})
	got := make([]string, 0, len(s.Tables()))
	for _, tbl := range s.Tables() {
		got = append(got, tbl.Name)
	}
	if !slices.Equal(got, []string{"b"}) {
		t.Fatalf("tables %v, want [b]", got)
	}
}

func TestConfigRefusesBadLines(t *testing.T) {
	for _, body := range []string{
		"version ^V(\\d+)__\n",
		"path db/*.sql\n",
		"path db/*.sql\nversion ^V\\d+__\n",
		"path db/*.sql\nversion ^V(\\d+)__\nrollback (\n",
		"path db/*.sql\nversion ^V(\\d+)__\nnope x\n",
		"path\n",
	} {
		if _, err := migration.Parse(body); err == nil {
			t.Errorf("%q parsed, want an error", body)
		}
	}
}

func TestGlobsMatchOneOrManyDirectories(t *testing.T) {
	for glob, cases := range map[string]map[string]bool{
		"db/*.sql":         {"db/V1.sql": true, "db/x/V1.sql": false},
		"db/**/*.sql":      {"db/V1.sql": true, "db/x/y/V1.sql": true, "dbx/V1.sql": false},
		"tests/**":         {"tests/a/b.go": true, "tests": false},
		"db/V?__a.sql":     {"db/V1__a.sql": true, "db/V12__a.sql": false},
		"src/db.migration": {"src/db.migration": true, "src/dbxmigration": false},
	} {
		re := migration.Glob(glob)
		for name, want := range cases {
			if got := re.MatchString(name); got != want {
				t.Errorf("Glob(%q).Match(%q) = %v, want %v", glob, name, got, want)
			}
		}
	}
}
