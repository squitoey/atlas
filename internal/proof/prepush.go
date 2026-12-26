package proof

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

func PrePush(dir string, level Level, stdin io.Reader, stdout, stderr io.Writer) ([]Outcome, error) {
	commits, err := pushedCommits(dir, stdin)
	if err != nil {
		return nil, err
	}
	var outcomes []Outcome
	for _, commit := range commits {
		outcome, err := ProveRev(dir, commit, level, stdout, stderr)
		if err != nil {
			return outcomes, fmt.Errorf("pushed commit %s: %w", commit, err)
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes, nil
}

func pushedCommits(dir string, stdin io.Reader) ([]string, error) {
	var commits []string
	seen := map[string]bool{}
	scanner := bufio.NewScanner(stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 4 {
			return nil, fmt.Errorf("pre-push line %q: want four fields, <local ref> <local sha> <remote ref> <remote sha>", line)
		}
		sha := fields[1]
		if strings.Trim(sha, "0") == "" {
			continue
		}
		if _, err := git(dir, "cat-file", "-t", sha); err != nil {
			return nil, fmt.Errorf("pre-push line %q: %w", line, err)
		}
		commit, err := git(dir, "rev-parse", "--verify", "--quiet", "--end-of-options", sha+"^{commit}")
		if err != nil {
			continue
		}
		tree, err := treeOf(dir, commit)
		if err != nil {
			return nil, err
		}
		if seen[tree] {
			continue
		}
		seen[tree] = true
		commits = append(commits, commit)
	}
	return commits, scanner.Err()
}
