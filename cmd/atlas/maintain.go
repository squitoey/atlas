package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/squitoey/atlas/internal/maintain"
)

type maintainEnv struct {
	client      maintain.Doer
	getenv      func(string) string
	now         func() time.Time
	rollbarBase string
}

var defaultMaintainEnv = maintainEnv{
	client: &http.Client{Timeout: 2 * time.Minute},
	getenv: os.Getenv,
	now:    time.Now,
}

func runMaintain(args []string, stdout, stderr io.Writer) int {
	return runMaintainWith(defaultMaintainEnv, args, stdout, stderr)
}

func runMaintainWith(env maintainEnv, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "sweep" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("atlas maintain sweep", flag.ContinueOnError)
	fs.SetOutput(stderr)
	since := fs.Duration("since", 24*time.Hour, "how far back to look")
	outPath := fs.String("out", "", "write the findings JSON to this file")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cfg, err := maintain.Load(".")
	if err != nil {
		fmt.Fprintln(stderr, "atlas maintain:", err)
		return 2
	}
	findings, err := maintain.Sweep(context.Background(), cfg, maintain.Options{
		Since:       *since,
		Now:         env.now(),
		Client:      env.client,
		Getenv:      env.getenv,
		RollbarBase: env.rollbarBase,
	})
	if err != nil {
		fmt.Fprintln(stderr, "atlas maintain:", err)
		return 2
	}
	if findings == nil {
		findings = []maintain.Finding{}
	}
	body, err := json.MarshalIndent(findings, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, "atlas maintain:", err)
		return 2
	}
	body = append(body, '\n')
	summary := maintain.Summary(findings, *since)
	if *outPath == "" {
		_, _ = stdout.Write(body)
		fmt.Fprint(stderr, summary)
		return 0
	}
	if err := os.WriteFile(*outPath, body, 0o600); err != nil {
		fmt.Fprintln(stderr, "atlas maintain:", err)
		return 2
	}
	fmt.Fprint(stdout, summary)
	return 0
}
