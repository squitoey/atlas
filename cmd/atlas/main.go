package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/squitoey/atlas/internal/gitscan"
	"github.com/squitoey/atlas/internal/guard"
	"github.com/squitoey/atlas/internal/terms"
)

const usage = `usage:
  atlas terms staged          refuse staged files that contain a private term
  atlas terms message <file>  refuse a commit message that contains a private term
  atlas terms history         refuse any commit message or added line, on any ref, that contains a private term
  atlas claims <file>         refuse a claim of breadth not followed by the cases checked, each with evidence
  atlas lint                  refuse findings in this repository beyond .atlas/lint-baseline, if it exists
  atlas lint --baseline-write record today's findings in .atlas/lint-baseline
  atlas guard                 answer a coding agent's PreToolUse hook: allow, or deny with the reason
  atlas proof [--level l] [rev]
                              run the .atlas/test command for level fast (default), full or deep on rev's
                              tree (default the clean checkout), in a temporary worktree unless rev is the
                              clean checkout, and record a passing note at that level; a tree with a pass
                              at that level or higher is not rerun
  atlas proof [--level l] --pre-push
                              prove the tree of every commit named on a pre-push hook's stdin, once per tree,
                              skipping deletions and refs that are not commits
  atlas proof verify [--level l] [rev]
                              refuse a revision whose tree has no pass at level l or higher (default fast, HEAD)
  atlas proof verify --red [rev]
                              refuse a revision whose tree has no red proof
  atlas proof red [--base rev] <test>...
                              run the fast command on the commit before the fix (default HEAD^) with only
                              these test files from HEAD, and record a red proof only if it fails
  atlas proof push <remote>   merge in the remote's proof notes, then push them
  atlas proof fetch <remote>  fetch the remote's proof notes
  atlas verdict record accepted|rejected --item <id> --by <name> --reasons <file> [rev]
                              on a clean tree, record a verdict for one item on rev's tree (default HEAD),
                              with one reason per non-empty line; exit 3 once the item has two rejections
  atlas verdict verify [--item <id>] [rev]
                              refuse a revision whose tree is not accepted (for that item, or for every item)
  atlas verdict show [rev]    print the verdict note on rev's tree
  atlas verdict rejections --item <id>
                              print how many trees of this item were rejected
  atlas verdict push <remote> merge in the remote's verdict and item notes, then push them
  atlas verdict fetch <remote>
                              merge in the remote's verdict and item notes
  atlas migration check [--base <rev>]
                              refuse a migration that does not ship alone, in version order, reversible, and outside schema debt; then write the census
  atlas schema census [--base <rev>] [--out <file>]
                              compare each new table and column with the existing schema and the glossary
  atlas merge <pr> [--dry-run]
                              print each merge gate as ok or missing at the pull request's head; merge it
                              with --match-head-commit only when every gate holds (never with --dry-run)
  atlas maintain sweep [--since 24h] [--out file]
                              read the error and analytics services in .atlas/maintain and print findings
                              as JSON (to --out, with a summary on stdout), never writing to them
  atlas stage [--json]        list every open atlas:question in the repositories .atlas/repos names, oldest first
  atlas stage <issue> [--tree] [--json]
                              print the issue's kind, its first unmet gate, the skill that produces it, and its
                              stop cases; --tree walks sub-issues and dependencies, dependencies first
  atlas stage --pr-evidence <pr> [--json]
                              print the pull request's Evidence section, read from the notes at its head
  atlas version              print the version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) >= 2 && args[0] == "terms":
		return runTerms(args[1], args[2:], stdout, stderr)
	case len(args) == 1 && args[0] == "version":
		return runVersion(stdout)
	case len(args) >= 1 && args[0] == "claims":
		return runClaims(args[1:], stdout, stderr)
	case len(args) >= 1 && args[0] == "lint":
		return runLint(args[1:], stdout, stderr)
	case len(args) == 1 && args[0] == "guard":
		return runGuard(os.Stdin, stdout)
	case len(args) >= 1 && args[0] == "proof":
		return runProof(args[1:], os.Stdin, stdout, stderr)
	case len(args) >= 1 && args[0] == "verdict":
		return runVerdict(args[1:], stdout, stderr)
	case len(args) >= 2 && (args[0] == "migration" || args[0] == "schema"):
		return runMigration(args[0]+" "+args[1], args[2:], stdout, stderr)
	case len(args) >= 1 && args[0] == "merge":
		return runMerge(args[1:], stdout, stderr)
	case len(args) >= 1 && args[0] == "maintain":
		return runMaintain(args[1:], stdout, stderr)
	case len(args) >= 1 && args[0] == "stage":
		return runStage(args[1:], stdout, stderr)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

func report(stderr io.Writer, what string, err error) int {
	if err != nil {
		fmt.Fprintln(stderr, what+":", err)
		return 2
	}
	return 0
}

type hookInput struct {
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		Command string `json:"command"`
	} `json:"tool_input"`
	Cwd string `json:"cwd"`
}

type hookDecision struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision"`
	PermissionDecisionReason string `json:"permissionDecisionReason"`
}

func runGuard(stdin io.Reader, stdout io.Writer) int {
	var in hookInput
	if err := json.NewDecoder(stdin).Decode(&in); err != nil {
		return deny(stdout, "unreadable", "atlas guard could not read the hook input, so it refuses: "+err.Error())
	}
	if in.ToolName != "Bash" {
		return 0
	}
	dir := in.Cwd
	if dir == "" {
		dir = "."
	}
	production, err := guard.LoadProduction(dir)
	if err != nil {
		return deny(stdout, "unreadable", "atlas guard could not read "+guard.ProductionList+", so it refuses: "+err.Error())
	}
	if d := guard.Check(in.ToolInput.Command, in.Cwd, production); d.Deny {
		return deny(stdout, d.Rule, d.Reason)
	}
	return 0
}

func deny(stdout io.Writer, rule, reason string) int {
	out := map[string]hookDecision{"hookSpecificOutput": {
		HookEventName:            "PreToolUse",
		PermissionDecision:       "deny",
		PermissionDecisionReason: "atlas guard " + rule + ": " + reason,
	}}
	if err := json.NewEncoder(stdout).Encode(out); err != nil {
		return 2
	}
	return 0
}

func runTerms(mode string, rest []string, stdout, stderr io.Writer) int {
	list, err := terms.Load()
	if err != nil {
		fmt.Fprintln(stderr, "atlas terms:", err)
		return 2
	}
	texts, err := collect(mode, rest)
	if err != nil {
		fmt.Fprintln(stderr, "atlas terms:", err)
		return 2
	}
	found := 0
	for _, text := range texts {
		for _, m := range list.Find(text.Body) {
			found++
			fmt.Fprintf(stdout, "%s:%d: private term #%d\n", text.Where, text.Line+m.Line-1, m.Term)
		}
	}
	if found > 0 {
		fmt.Fprintf(stderr, "atlas terms: %d private term(s) found; this repo is public\n", found)
		return 1
	}
	return 0
}

func collect(mode string, rest []string) ([]gitscan.Text, error) {
	switch {
	case mode == "staged" && len(rest) == 0:
		return gitscan.Staged(".")
	case mode == "history" && len(rest) == 0:
		return gitscan.History(".")
	case mode == "message" && len(rest) == 1:
		body, err := os.ReadFile(rest[0])
		if err != nil {
			return nil, err
		}
		return []gitscan.Text{{Where: "commit message", Line: 1, Body: string(body)}}, nil
	}
	return nil, fmt.Errorf("unknown command %q\n%s", append([]string{mode}, rest...), usage)
}
