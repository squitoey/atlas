package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMergeNeedsOnePullRequestAndOnlyTheDryRunFlag(t *testing.T) {
	for _, args := range [][]string{{"merge"}, {"merge", "12", "13"}, {"merge", "--force", "12"}, {"merge", "--dry-run"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "atlas merge <pr> [--dry-run]") {
			t.Errorf("%q: exit %d, stderr %q; want 2 and the usage", args, code, stderr.String())
		}
	}
}
