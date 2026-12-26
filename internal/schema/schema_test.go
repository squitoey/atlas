package schema_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/schema"
)

func build(t *testing.T, sources ...schema.Source) *schema.Schema {
	t.Helper()
	return schema.Build(sources)
}

func sqlFile(body string) schema.Source {
	return schema.Source{Path: "db/V1__init.sql", Body: body}
}

func table(t *testing.T, s *schema.Schema, name string) schema.Table {
	t.Helper()
	tbl, ok := s.Table(name)
	if !ok {
		t.Fatalf("no table %q; have %v", name, names(s))
	}
	return tbl
}

func names(s *schema.Schema) []string {
	out := make([]string, 0, len(s.Tables()))
	for _, t := range s.Tables() {
		out = append(out, t.Name)
	}
	return out
}

func wantColumns(t *testing.T, tbl schema.Table, want ...string) {
	t.Helper()
	if !slices.Equal(tbl.Columns, want) {
		t.Fatalf("%s columns %v, want %v", tbl.Name, tbl.Columns, want)
	}
}

func TestCreateTableReadsBackticksQuotesIfNotExistsAndSchemaPrefixes(t *testing.T) {
	s := build(t, sqlFile("CREATE TABLE IF NOT EXISTS `shop`.`Orders` (\n"+
		"  `id` BIGINT NOT NULL AUTO_INCREMENT,\n"+
		"  \"customer_id\" BIGINT REFERENCES customers(id),\n"+
		"  total DECIMAL(10, 2) DEFAULT 0,\n"+
		"  note VARCHAR(20) DEFAULT 'a, (b)',\n"+
		"  PRIMARY KEY (`id`),\n"+
		"  CONSTRAINT fk_store FOREIGN KEY (store_id) REFERENCES `stores` (`id`)\n"+
		") ENGINE=InnoDB;\n"+
		"create temporary table [scratch] ([value] int);"))
	orders := table(t, s, "orders")
	wantColumns(t, orders, "id", "customer_id", "total", "note")
	if !slices.Equal(orders.Refs, []string{"customers", "stores"}) {
		t.Fatalf("refs %v, want customers and stores", orders.Refs)
	}
	wantColumns(t, table(t, s, "scratch"), "value")
}

func TestAlterTableAddsColumnsWithOrWithoutTheColumnKeywordAndForeignKeys(t *testing.T) {
	s := build(t, sqlFile(`
CREATE TABLE orders (id INT);
ALTER TABLE orders ADD COLUMN status VARCHAR(10);
ALTER TABLE orders ADD COLUMN IF NOT EXISTS placed_at TIMESTAMP, ADD paid BOOLEAN;
ALTER TABLE orders ADD (city VARCHAR(10), zip VARCHAR(10));
ALTER TABLE orders ADD CONSTRAINT fk_c FOREIGN KEY (customer_id) REFERENCES customers (id);
ALTER TABLE orders ADD INDEX idx_status (status);
`))
	orders := table(t, s, "orders")
	wantColumns(t, orders, "id", "status", "placed_at", "paid", "city", "zip")
	if !slices.Equal(orders.Refs, []string{"customers"}) {
		t.Fatalf("refs %v, want customers", orders.Refs)
	}
}

func TestAlterTableDropsAndRenamesColumnsButNotConstraints(t *testing.T) {
	s := build(t, sqlFile(`
CREATE TABLE orders (id INT, old_name INT, legacy INT, extra INT, mysql_old INT);
ALTER TABLE orders DROP COLUMN legacy;
ALTER TABLE orders DROP extra, DROP FOREIGN KEY fk_x, DROP INDEX idx_y, DROP PRIMARY KEY;
ALTER TABLE orders RENAME COLUMN old_name TO new_name;
ALTER TABLE orders CHANGE mysql_old mysql_new INT;
`))
	wantColumns(t, table(t, s, "orders"), "id", "new_name", "mysql_new")
}

func TestDropTableAndBothRenameFormsAndRenamesFollowForeignKeys(t *testing.T) {
	s := build(t, sqlFile(`
CREATE TABLE a (id INT);
CREATE TABLE b (id INT);
CREATE TABLE c (id INT);
CREATE TABLE d (id INT, a_id INT REFERENCES a(id));
CREATE TABLE gone (id INT);
DROP TABLE IF EXISTS gone, missing CASCADE;
RENAME TABLE a TO a2, b TO b2;
ALTER TABLE c RENAME TO c2;
`))
	if got, want := names(s), []string{"a2", "b2", "c2", "d"}; !slices.Equal(got, want) {
		t.Fatalf("tables %v, want %v", got, want)
	}
	if refs := table(t, s, "d").Refs; !slices.Equal(refs, []string{"a2"}) {
		t.Fatalf("refs %v, want a2 after the rename", refs)
	}
}

func TestMigrationsApplyInTheOrderGiven(t *testing.T) {
	s := build(t,
		schema.Source{Path: "V1__a.sql", Body: "CREATE TABLE a (id INT);"},
		schema.Source{Path: "V2__b.sql", Body: "ALTER TABLE a ADD name TEXT;"},
	)
	wantColumns(t, table(t, s, "a"), "id", "name")
}

func TestSQLInJavaStringConcatenationAndTextBlocks(t *testing.T) {
	java := `package db.migration;

// don't read this comment's quotes
public class V3__Orders extends BaseJavaMigration {
    public void migrate(Context context) {
        log.info("migrating");
        execute("CREATE TABLE orders (" +
            "id BIGINT, " +
            "label VARCHAR(10) DEFAULT 'x'" +
            ")");
        execute("""
            ALTER TABLE orders ADD COLUMN status VARCHAR(10)
            """);
        char q = '"';
    }
}
`
	s := build(t, schema.Source{Path: "db/V3__Orders.java", Body: java})
	wantColumns(t, table(t, s, "orders"), "id", "label", "status")
}

func TestSQLInKotlinRawStringsAndTypeScriptTemplateLiterals(t *testing.T) {
	kotlin := `class V4 : Migration {
    override fun up() = exec("""
        CREATE TABLE ` + "`gift_cards`" + ` (code TEXT, balance INT)
    """)
}`
	ts := "export async function up(db: Db): Promise<void> {\n" +
		"  /* it's fine */\n" +
		"  await db.query(`CREATE TABLE \\`gift_card_uses\\` (\n" +
		"    card_code TEXT REFERENCES gift_cards(code),\n" +
		"    used_at TIMESTAMP\n" +
		"  )`);\n" +
		"  await db.query('ALTER TABLE gift_cards ADD expires_at TIMESTAMP');\n" +
		"}\n"
	s := build(t,
		schema.Source{Path: "V4__cards.kt", Body: kotlin},
		schema.Source{Path: "V5__uses.ts", Body: ts},
	)
	wantColumns(t, table(t, s, "gift_cards"), "code", "balance", "expires_at")
	uses := table(t, s, "gift_card_uses")
	wantColumns(t, uses, "card_code", "used_at")
	if !slices.Equal(uses.Refs, []string{"gift_cards"}) {
		t.Fatalf("refs %v, want gift_cards", uses.Refs)
	}
}

func TestSQLCommentsAndStringsDoNotCreateTables(t *testing.T) {
	s := build(t, sqlFile(`
-- CREATE TABLE commented (id INT);
/* CREATE TABLE blocked (id INT); */
INSERT INTO notes VALUES ('CREATE TABLE quoted (id INT)');
DO $$ BEGIN CREATE TABLE dollar (id INT); END $$;
CREATE TABLE real (id INT);
`))
	if got := names(s); !slices.Equal(got, []string{"real"}) {
		t.Fatalf("tables %v, want only real", got)
	}
}

func TestTokensSplitAndSingularizeSimplePlurals(t *testing.T) {
	for name, want := range map[string]string{
		"customer_addresses": "customer address",
		"categories":         "category",
		"OrderItems":         "order item",
		"boxes":              "box",
		"status":             "status",
		"glass":              "glass",
	} {
		if got := strings.Join(schema.Tokens(name), " "); got != want {
			t.Errorf("Tokens(%q) = %q, want %q", name, got, want)
		}
	}
}
