package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStageRefusesFlagsThatDoNotFit(t *testing.T) {
	for _, args := range [][]string{
		{"stage", "--tree"},
		{"stage", "--pr-evidence"},
		{"stage", "--pr-evidence", "9", "--tree"},
		{"stage", "#1", "#2"},
		{"stage", "--json", "--json"},
		{"stage", "--force"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "atlas stage <issue> [--tree] [--json]") {
			t.Errorf("%q: exit %d, stderr %q; want 2 and the usage", args, code, stderr.String())
		}
	}
}

func TestStageAcceptsEachForm(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"--json"},
		{"#1"},
		{"o/r#1", "--tree", "--json"},
		{"--pr-evidence", "9"},
		{"--json", "--pr-evidence", "https://example.com/o/r/pull/9"},
	} {
		if _, ok := parseStageArgs(args); !ok {
			t.Errorf("%q refused", args)
		}
	}
}
