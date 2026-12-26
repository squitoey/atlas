package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/squitoey/atlas/internal/stage"
)

type stageArgs struct {
	target   string
	tree     bool
	json     bool
	evidence bool
}

func parseStageArgs(args []string) (stageArgs, bool) {
	var a stageArgs
	for _, arg := range args {
		switch {
		case arg == "--tree" && !a.tree:
			a.tree = true
		case arg == "--json" && !a.json:
			a.json = true
		case arg == "--pr-evidence" && !a.evidence:
			a.evidence = true
		case a.target == "" && arg != "" && arg[0] != '-':
			a.target = arg
		default:
			return a, false
		}
	}
	if a.evidence && (a.target == "" || a.tree) || a.tree && a.target == "" {
		return a, false
	}
	return a, true
}

func runStage(args []string, stdout, stderr io.Writer) int {
	a, ok := parseStageArgs(args)
	if !ok {
		fmt.Fprint(stderr, usage)
		return 2
	}
	ctx := context.Background()
	s, err := stage.New(ctx, ".", stage.NewGitHub("."))
	if err != nil {
		return report(stderr, "atlas stage", err)
	}
	var value any
	var text string
	switch {
	case a.evidence:
		ev, err := s.PREvidence(ctx, a.target)
		if err != nil {
			return report(stderr, "atlas stage", err)
		}
		value, text = ev, ev.Markdown
	case a.target == "":
		stops, err := s.Questions(ctx)
		if err != nil {
			return report(stderr, "atlas stage", err)
		}
		value, text = stops, stage.QuestionsText(stops)
	default:
		ref, err := s.Parse(a.target)
		if err != nil {
			return report(stderr, "atlas stage", err)
		}
		if a.tree {
			t, err := s.Tree(ctx, ref)
			if err != nil {
				return report(stderr, "atlas stage", err)
			}
			value, text = t, t.Text()
		} else {
			r, err := s.Stage(ctx, ref)
			if err != nil {
				return report(stderr, "atlas stage", err)
			}
			value, text = r, r.Text()
		}
	}
	if !a.json {
		fmt.Fprint(stdout, text)
		return 0
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return report(stderr, "atlas stage", enc.Encode(value))
}
