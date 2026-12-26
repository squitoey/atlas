package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/lint/baseline"
	"github.com/squitoey/atlas/internal/migration"
	"github.com/squitoey/atlas/internal/repoconfig"
	"github.com/squitoey/atlas/internal/schema"
)

func isolateGit(t *testing.T) {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields(string(out)) {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}

func migrationRepo(t *testing.T) string {
	t.Helper()
	isolateGit(t)
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
		{"config", "core.hooksPath", "/dev/null"},
	} {
		gitIn(t, dir, args...)
	}
	writeRepoFile(t, dir, migration.ConfigPath, "path db/*.sql\ntest db/tests/*\nversion ^V(\\d+)__\n")
	writeRepoFile(t, dir, repoconfig.EvidenceConfig, "evidence\n")
	writeRepoFile(t, dir, "db/V1__customers.sql", "CREATE TABLE customers (id INT, email TEXT);\nCREATE TABLE shipping_addresses (id INT, customer_id INT REFERENCES customers(id), street TEXT, city TEXT);\n")
	writeRepoFile(t, dir, "src/app.go", "package app\n")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "base")
	gitIn(t, dir, "branch", "base")
	gitIn(t, dir, "checkout", "-qb", "change")
	t.Chdir(dir)
	return dir
}

func writeRepoFile(t *testing.T, dir, name, body string) {
	t.Helper()
	full := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, dir string) {
	t.Helper()
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "change")
}

func TestMigrationCheckSaysSoWhenTheChangeHasNoMigration(t *testing.T) {
	dir := migrationRepo(t)
	writeRepoFile(t, dir, "src/app.go", "package app\n\nvar A int\n")
	commitAll(t, dir)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migration", "check", "--base", "base"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, stderr.String())
	}
	if got := stdout.String(); got != "atlas migration: no migration in this change\n" {
		t.Fatalf("stdout %q", got)
	}
}

func TestMigrationCheckPrintsOneLinePerRefusalAndExitsOne(t *testing.T) {
	dir := migrationRepo(t)
	writeRepoFile(t, dir, "db/V1__customers.sql", "CREATE TABLE customers (id INT);\n")
	writeRepoFile(t, dir, "db/V1__orders.sql", "CREATE TABLE orders (id INT);\n")
	writeRepoFile(t, dir, "src/app.go", "package app\n\nvar A int\n")
	commitAll(t, dir)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migration", "check", "--base", "base"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1; stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	want := []string{
		"atlas migration: db/V1__customers.sql changes an existing migration (status M)",
		"atlas migration: src/app.go is neither a migration nor a migration test",
		"atlas migration: db/V1__orders.sql has version 1, not above the base's highest version 1",
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != len(want) {
		t.Fatalf("stdout %q, want %d lines", stdout.String(), len(want))
	}
	for i, w := range want {
		if !strings.HasPrefix(lines[i], w) {
			t.Errorf("line %d %q, want prefix %q", i, lines[i], w)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "evidence", censusReport)); err == nil {
		t.Fatal("a refused change wrote a census")
	}
}

func TestMigrationCheckPassesAMigrationAloneAndWritesTheCensusToTheEvidence(t *testing.T) {
	dir := migrationRepo(t)
	writeRepoFile(t, dir, "db/V2__customer_address.sql", "CREATE TABLE `customer_address` (customer_id INT REFERENCES customers(id), street TEXT, city TEXT);\n")
	writeRepoFile(t, dir, "db/tests/address_test.sql", "SELECT 1;\n")
	commitAll(t, dir)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migration", "check", "--base", "base"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	report, err := os.ReadFile(filepath.Join(dir, "evidence", censusReport))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(report), "## New table `customer_address`") || !strings.Contains(string(report), "`shipping_addresses` | yes") {
		t.Fatalf("census:\n%s", report)
	}
}

func TestMigrationCheckRefusesANewTableCloseToADebtGroup(t *testing.T) {
	dir := migrationRepo(t)
	writeRepoFile(t, dir, schema.DebtPath, "total 0\ngroup address: shipping_addresses billing_address\n")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "debt")
	gitIn(t, dir, "branch", "-f", "base")
	writeRepoFile(t, dir, "db/V2__customer_address.sql", "CREATE TABLE customer_address (customer_id INT REFERENCES customers(id), street TEXT, city TEXT);\n")
	commitAll(t, dir)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migration", "check", "--base", "base"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1; stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "in schema-debt group address") {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestMigrationCheckIsOffWithoutAConfig(t *testing.T) {
	dir := migrationRepo(t)
	if err := os.Remove(filepath.Join(dir, migration.ConfigPath)); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migration", "check", "--base", "base"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "gate is off") {
		t.Fatalf("exit %d, stdout %q", code, stdout.String())
	}
}

func TestSchemaCensusWritesToOutAndRefusesABrokenConfig(t *testing.T) {
	dir := migrationRepo(t)
	writeRepoFile(t, dir, "db/V2__orders.sql", "CREATE TABLE orders (id INT);\n")
	commitAll(t, dir)
	out := filepath.Join(dir, "census.md")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"schema", "census", "--base", "base", "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, stderr.String())
	}
	if body, err := os.ReadFile(out); err != nil || !strings.Contains(string(body), "## New table `orders`") {
		t.Fatalf("census %q, err %v", body, err)
	}
	writeRepoFile(t, dir, migration.ConfigPath, "path db/*.sql\n")
	if code := run([]string{"schema", "census", "--base", "base"}, &stdout, &stderr); code != 2 {
		t.Fatalf("broken config: exit %d, want 2", code)
	}
}

func TestLintPrintsTheShrinkNoticeWithoutFailing(t *testing.T) {
	dir := migrationRepo(t)
	writeRepoFile(t, dir, schema.DebtPath, "total 1\ngroup address: shipping_addresses billing_address\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"lint"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stdout %q", code, stdout.String())
	}
	if got := stdout.String(); got != "schema-debt can shrink: total 0\n" {
		t.Fatalf("stdout %q", got)
	}
}

func TestLintBaselineWriteLeavesTheShrinkNoticeOutOfTheBaseline(t *testing.T) {
	dir := migrationRepo(t)
	writeRepoFile(t, dir, schema.DebtPath, "total 1\ngroup address: shipping_addresses billing_address\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"lint", "--baseline-write"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, stderr.String())
	}
	want := "schema-debt can shrink: total 0\natlas lint: " + baseline.Path + " records 0 finding(s)\n"
	if got := stdout.String(); got != want {
		t.Fatalf("stdout %q, want %q", got, want)
	}
	if body, err := os.ReadFile(filepath.Join(dir, baseline.Path)); err != nil || len(body) != 0 {
		t.Fatalf("baseline %q, err %v; want it empty", body, err)
	}
	stdout.Reset()
	if code := run([]string{"lint"}, &stdout, &stderr); code != 0 || stdout.String() != "schema-debt can shrink: total 0\n" {
		t.Fatalf("with a baseline: exit %d, stdout %q", code, stdout.String())
	}
}
