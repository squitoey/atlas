package gates

import (
	"context"
	"fmt"
	"io"
)

type Outcome int

const (
	Refused Outcome = iota
	WouldMerge
	Merged
)

func Merge(ctx context.Context, repoDir string, client Client, ref string, dryRun bool, out io.Writer) (Outcome, error) {
	pr, err := client.PullRequest(ctx, ref)
	if err != nil {
		return Refused, err
	}
	results, policy, err := evaluate(ctx, repoDir, client, pr)
	if err != nil {
		return Refused, err
	}
	held := 0
	for _, r := range results {
		fmt.Fprintln(out, r)
		if r.OK {
			held++
		}
	}
	if held < len(results) {
		fmt.Fprintf(out, "atlas merge: #%d not merged; %d of %d gates missing\n", pr.Number, len(results)-held, len(results))
		return Refused, nil
	}
	if dryRun {
		fmt.Fprintf(out, "atlas merge: #%d would merge %s with %s (dry run)\n", pr.Number, short(pr.HeadSHA), policy.Method)
		return WouldMerge, nil
	}
	if err := client.Merge(ctx, pr.Number, policy.Method, pr.HeadSHA); err != nil {
		return Refused, err
	}
	fmt.Fprintf(out, "atlas merge: #%d merged at %s with %s\n", pr.Number, short(pr.HeadSHA), policy.Method)
	return Merged, nil
}
