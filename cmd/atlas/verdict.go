package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/squitoey/atlas/internal/verdict"
)

func runVerdict(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "record":
			if len(args) >= 2 {
				return runVerdictRecord(args[1], args[2:], stdout, stderr)
			}
		case "verify":
			return runVerdictVerify(args[1:], stdout, stderr)
		case "show":
			return runVerdictShow(args[1:], stdout, stderr)
		case "rejections":
			return runVerdictRejections(args[1:], stdout, stderr)
		case "push":
			if len(args) == 2 {
				return report(stderr, "atlas verdict push", verdict.Push(".", args[1]))
			}
		case "fetch":
			if len(args) == 2 {
				return report(stderr, "atlas verdict fetch", verdict.Fetch(".", args[1]))
			}
		}
	}
	fmt.Fprint(stderr, usage)
	return 2
}

func runVerdictRecord(name string, args []string, stdout, stderr io.Writer) int {
	result, err := verdict.ParseResult(name)
	if err != nil {
		fmt.Fprintln(stderr, "atlas verdict:", err)
		return 2
	}
	flags := verdictFlags()
	item := flags.String("item", "", "")
	by := flags.String("by", "", "")
	reasons := flags.String("reasons", "", "")
	rev, ok := parseVerdictFlags(flags, args)
	if !ok || *item == "" || *by == "" || *reasons == "" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	tree, count, err := verdict.Record(".", rev, verdict.Entry{Item: *item, By: *by, Result: result}, *reasons)
	if err != nil {
		fmt.Fprintln(stderr, "atlas verdict:", err)
		return 2
	}
	fmt.Fprintf(stdout, "atlas verdict: %s recorded for %s on tree %s\n", result, *item, tree)
	if result == verdict.Rejected && count >= verdict.StopAfter {
		fmt.Fprintf(stderr, "atlas verdict: %s rejected twice; stop case attack-the-premise: ask the owner before another fix\n", *item)
		return 3
	}
	return 0
}

func runVerdictVerify(args []string, stdout, stderr io.Writer) int {
	flags := verdictFlags()
	item := flags.String("item", "", "")
	rev, ok := parseVerdictFlags(flags, args)
	if !ok {
		fmt.Fprint(stderr, usage)
		return 2
	}
	tree, err := verdict.Verify(".", rev, *item)
	if err != nil {
		fmt.Fprintf(stderr, "atlas verdict verify %s (tree %s): %v\n", rev, tree, err)
		return 1
	}
	what := "every item"
	if *item != "" {
		what = *item
	}
	fmt.Fprintf(stdout, "atlas verdict verify: %s (tree %s) is accepted for %s\n", rev, tree, what)
	return 0
}

func runVerdictShow(args []string, stdout, stderr io.Writer) int {
	flags := verdictFlags()
	rev, ok := parseVerdictFlags(flags, args)
	if !ok {
		fmt.Fprint(stderr, usage)
		return 2
	}
	body, err := verdict.Show(".", rev)
	if errors.Is(err, verdict.ErrNoVerdict) {
		fmt.Fprintln(stderr, "atlas verdict show:", err)
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, "atlas verdict show:", err)
		return 2
	}
	fmt.Fprintln(stdout, body)
	return 0
}

func runVerdictRejections(args []string, stdout, stderr io.Writer) int {
	flags := verdictFlags()
	item := flags.String("item", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *item == "" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	count, err := verdict.Rejections(".", *item)
	if err != nil {
		fmt.Fprintln(stderr, "atlas verdict rejections:", err)
		return 2
	}
	fmt.Fprintln(stdout, count)
	return 0
}

func verdictFlags() *flag.FlagSet {
	flags := flag.NewFlagSet("atlas verdict", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}

func parseVerdictFlags(flags *flag.FlagSet, args []string) (string, bool) {
	if err := flags.Parse(args); err != nil || flags.NArg() > 1 {
		return "", false
	}
	if flags.NArg() == 1 {
		return flags.Arg(0), true
	}
	return "HEAD", true
}
