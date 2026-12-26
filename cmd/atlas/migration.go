package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/squitoey/atlas/internal/migration"
	"github.com/squitoey/atlas/internal/repoconfig"
	"github.com/squitoey/atlas/internal/schema"
)

const censusReport = migration.CensusReport

func runMigration(command string, rest []string, stdout, stderr io.Writer) int {
	flags, err := parseFlags(rest, command == "schema census")
	if err != nil {
		fmt.Fprintf(stderr, "atlas %s: %v\n%s", command, err, usage)
		return 2
	}
	switch command {
	case "migration check":
		return runMigrationCheck(flags, stdout, stderr)
	case "schema census":
		return runCensus(flags, stdout, stderr)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

type censusFlags struct {
	base string
	out  string
}

func parseFlags(args []string, allowOut bool) (censusFlags, error) {
	var f censusFlags
	for i := 0; i < len(args); i += 2 {
		if i+1 >= len(args) {
			return f, fmt.Errorf("%s needs a value", args[i])
		}
		switch {
		case args[i] == "--base":
			f.base = args[i+1]
		case args[i] == "--out" && allowOut:
			f.out = args[i+1]
		default:
			return f, fmt.Errorf("unknown argument %q", args[i])
		}
	}
	return f, nil
}

func runMigrationCheck(flags censusFlags, stdout, stderr io.Writer) int {
	gate, err := migration.Open(".", flags.base)
	if err != nil {
		fmt.Fprintln(stderr, "atlas migration:", err)
		return 2
	}
	if gate == nil {
		fmt.Fprintf(stdout, "atlas migration: no %s, so the gate is off\n", migration.ConfigPath)
		return 0
	}
	if !gate.Touched() {
		fmt.Fprintln(stdout, "atlas migration: no migration in this change")
		return 0
	}
	census := gate.Census()
	if refusals := gate.Refusals(census); len(refusals) > 0 {
		for _, r := range refusals {
			fmt.Fprintln(stdout, "atlas migration:", r)
		}
		return 1
	}
	where, err := writeCensus(census, "", stdout)
	if err != nil {
		fmt.Fprintln(stderr, "atlas migration:", err)
		return 2
	}
	fmt.Fprintln(stderr, "atlas migration: the change passes; census written to "+where)
	return 0
}

func runCensus(flags censusFlags, stdout, stderr io.Writer) int {
	gate, err := migration.Open(".", flags.base)
	if err != nil {
		fmt.Fprintln(stderr, "atlas schema census:", err)
		return 2
	}
	if gate == nil {
		fmt.Fprintf(stderr, "atlas schema census: no %s names the migrations\n", migration.ConfigPath)
		return 2
	}
	if _, err := writeCensus(gate.Census(), flags.out, stdout); err != nil {
		fmt.Fprintln(stderr, "atlas schema census:", err)
		return 2
	}
	return 0
}

func writeCensus(census schema.Census, out string, stdout io.Writer) (string, error) {
	if out == "" {
		dir, err := repoconfig.EvidenceDir(".")
		if err != nil {
			return "", err
		}
		if dir != "" {
			out = path.Join(dir, censusReport)
		}
	}
	if out == "" {
		return "stdout", census.Markdown(stdout)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
		return "", err
	}
	f, err := os.Create(out)
	if err != nil {
		return "", err
	}
	return out, errors.Join(census.Markdown(f), f.Close())
}
