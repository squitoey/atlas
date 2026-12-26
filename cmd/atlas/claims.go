package main

import (
	"fmt"
	"io"
	"os"

	"github.com/squitoey/atlas/internal/claims"
	"github.com/squitoey/atlas/internal/repoconfig"
)

func runClaims(rest []string, stdout, stderr io.Writer) int {
	if len(rest) != 1 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	file := rest[0]
	dir, err := repoconfig.EvidenceDir(".")
	if err != nil {
		fmt.Fprintln(stderr, "atlas claims:", err)
		return 2
	}
	src, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintln(stderr, "atlas claims:", err)
		return 2
	}
	findings := claims.Check(src, claims.Options{Root: ".", EvidenceDir: dir})
	for _, f := range findings {
		fmt.Fprintf(stdout, "%s:%d: claims: \"%s\" is not followed by the cases checked, each with evidence\n", file, f.Line, f.Phrase)
	}
	if len(findings) > 0 {
		fmt.Fprintf(stderr, "atlas claims: %d claim(s) of breadth without the cases checked\n", len(findings))
		return 1
	}
	return 0
}
