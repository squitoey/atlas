package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/squitoey/atlas/internal/gitscan"
	"github.com/squitoey/atlas/internal/guard"
	"github.com/squitoey/atlas/internal/lint"
	"github.com/squitoey/atlas/internal/proof"
	"github.com/squitoey/atlas/internal/terms"
)

const usage = `usage:
  atlas terms staged          refuse staged files that contain a private term
  atlas terms message <file>  refuse a commit message that contains a private term
  atlas terms history         refuse any commit message or added line, on any ref, that contains a private term
  atlas lint                  refuse comments and markdown outside the allowlist in this repository
  atlas guard                 answer a coding agent's PreToolUse hook: allow, or deny with the reason
  atlas proof                 run .atlas/test on the committed tree and record a passing note
  atlas proof verify [rev]    refuse a revision whose tree has no passing proof (default HEAD)
  atlas proof push <remote>   merge in the remote's proof notes, then push them
  atlas proof fetch <remote>  fetch the remote's proof notes
  atlas migration check [--base <rev>]
                              refuse a migration that does not ship alone, in version order, reversible, and outside schema debt; then write the census
  atlas schema census [--base <rev>] [--out <file>]
                              compare each new table and column with the existing schema and the glossary
  atlas version               print the version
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
	case len(args) == 1 && args[0] == "lint":
		return runLint(stdout, stderr)
	case len(args) == 1 && args[0] == "guard":
		return runGuard(os.Stdin, stdout)
	case len(args) == 1 && args[0] == "proof":
		return runProofRecord(stdout, stderr)
	case len(args) >= 2 && args[0] == "proof":
		return runProof(args[1], args[2:], stdout, stderr)
	case len(args) >= 2 && (args[0] == "migration" || args[0] == "schema"):
		return runMigration(args[0]+" "+args[1], args[2:], stdout, stderr)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

func runProofRecord(stdout, stderr io.Writer) int {
	tree, err := proof.Run(".", stdout, stderr)
	if errors.Is(err, proof.ErrFailed) {
		fmt.Fprintln(stderr, "atlas proof:", err)
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, "atlas proof:", err)
		return 2
	}
	fmt.Fprintf(stdout, "atlas proof: pass recorded for tree %s\n", tree)
	return 0
}

func runProof(mode string, rest []string, stdout, stderr io.Writer) int {
	switch {
	case mode == "verify" && len(rest) <= 1:
		rev := "HEAD"
		for _, r := range rest {
			rev = r
		}
		tree, err := proof.Verify(".", rev)
		if err != nil {
			fmt.Fprintf(stderr, "atlas proof verify %s (tree %s): %v\n", rev, tree, err)
			return 1
		}
		fmt.Fprintf(stdout, "atlas proof verify: %s (tree %s) has a passing proof\n", rev, tree)
		return 0
	case mode == "push" && len(rest) == 1:
		return report(stderr, "atlas proof push", proof.Push(".", rest[0]))
	case mode == "fetch" && len(rest) == 1:
		return report(stderr, "atlas proof fetch", proof.Fetch(".", rest[0]))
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
	if d := guard.Check(in.ToolInput.Command, production); d.Deny {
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

func runLint(stdout, stderr io.Writer) int {
	findings, err := lint.Run(".")
	if err != nil {
		fmt.Fprintln(stderr, "atlas lint:", err)
		return 2
	}
	failed := 0
	for _, f := range findings {
		if f.Notice {
			fmt.Fprintln(stdout, f.Message)
			continue
		}
		failed++
		fmt.Fprintf(stdout, "%s:%d: %s: %s\n", f.Path, f.Line, f.Rule, f.Message)
	}
	if failed > 0 {
		fmt.Fprintf(stderr, "atlas lint: %d finding(s)\n", failed)
		return 1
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
