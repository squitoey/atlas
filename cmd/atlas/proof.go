package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/squitoey/atlas/internal/proof"
)

func runProof(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "verify":
			return runProofVerify(args[1:], stdout, stderr)
		case "red":
			return runProofRed(args[1:], stdout, stderr)
		case "push":
			if len(args) == 2 {
				return report(stderr, "atlas proof push", proof.Push(".", args[1]))
			}
		case "fetch":
			if len(args) == 2 {
				return report(stderr, "atlas proof fetch", proof.Fetch(".", args[1]))
			}
		}
	}
	return runProofRecord(args, stdin, stdout, stderr)
}

func runProofRecord(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := proofFlags()
	level := flags.String("level", string(proof.Fast), "")
	prePush := flags.Bool("pre-push", false, "")
	l, ok := parseProofFlags(flags, args, level, stderr)
	if !ok || flags.NArg() > 1 || (*prePush && flags.NArg() != 0) {
		fmt.Fprint(stderr, usage)
		return 2
	}
	var outcomes []proof.Outcome
	var err error
	switch {
	case *prePush:
		outcomes, err = proof.PrePush(".", l, stdin, stdout, stderr)
	case flags.NArg() == 1:
		var outcome proof.Outcome
		if outcome, err = proof.ProveRev(".", flags.Arg(0), l, stdout, stderr); err == nil {
			outcomes = append(outcomes, outcome)
		}
	default:
		var outcome proof.Outcome
		if outcome, err = proof.RunLevel(".", l, stdout, stderr); err == nil {
			outcomes = append(outcomes, outcome)
		}
	}
	for _, o := range outcomes {
		if o.Skipped {
			fmt.Fprintf(stdout, "atlas proof: tree %s already has a pass at level %s or higher; not rerun\n", o.Tree, l)
			continue
		}
		fmt.Fprintf(stdout, "atlas proof: %s pass recorded for tree %s\n", l, o.Tree)
	}
	if errors.Is(err, proof.ErrFailed) {
		fmt.Fprintln(stderr, "atlas proof:", err)
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, "atlas proof:", err)
		return 2
	}
	return 0
}

func runProofVerify(args []string, stdout, stderr io.Writer) int {
	flags := proofFlags()
	level := flags.String("level", string(proof.Fast), "")
	red := flags.Bool("red", false, "")
	l, ok := parseProofFlags(flags, args, level, stderr)
	if !ok || flags.NArg() > 1 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	rev := "HEAD"
	if flags.NArg() == 1 {
		rev = flags.Arg(0)
	}
	if *red {
		tree, err := proof.VerifyRed(".", rev)
		if err != nil {
			fmt.Fprintf(stderr, "atlas proof verify --red %s (tree %s): %v\n", rev, tree, err)
			return 1
		}
		fmt.Fprintf(stdout, "atlas proof verify: %s (tree %s) has a red proof\n", rev, tree)
		return 0
	}
	tree, err := proof.VerifyLevel(".", rev, l)
	if err != nil {
		fmt.Fprintf(stderr, "atlas proof verify %s (tree %s): %v\n", rev, tree, err)
		return 1
	}
	fmt.Fprintf(stdout, "atlas proof verify: %s (tree %s) has a passing proof at level %s or higher\n", rev, tree, l)
	return 0
}

func runProofRed(args []string, stdout, stderr io.Writer) int {
	flags := proofFlags()
	base := flags.String("base", "HEAD^", "")
	if err := flags.Parse(args); err != nil || flags.NArg() == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	tree, err := proof.Red(".", *base, flags.Args(), stdout, stderr)
	if errors.Is(err, proof.ErrNotRed) {
		fmt.Fprintln(stderr, "atlas proof red:", err)
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, "atlas proof red:", err)
		return 2
	}
	fmt.Fprintf(stdout, "atlas proof red: %s failed before the fix; red recorded for tree %s\n", strings.Join(flags.Args(), " "), tree)
	return 0
}

func proofFlags() *flag.FlagSet {
	flags := flag.NewFlagSet("atlas proof", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}

func parseProofFlags(flags *flag.FlagSet, args []string, level *string, stderr io.Writer) (proof.Level, bool) {
	if err := flags.Parse(args); err != nil {
		return "", false
	}
	l, err := proof.ParseLevel(*level)
	if err != nil {
		fmt.Fprintln(stderr, "atlas proof:", err)
		return "", false
	}
	return l, true
}
