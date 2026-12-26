package migration

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

type repo struct {
	dir       string
	mergeBase string
}

func openRepo(dir, base string) (*repo, error) {
	if base == "" {
		var err error
		if base, err = defaultBase(dir); err != nil {
			return nil, err
		}
	}
	mb, err := git(dir, nil, "merge-base", base, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("no merge base between %s and HEAD: %w", base, err)
	}
	return &repo{dir: dir, mergeBase: strings.TrimSpace(mb)}, nil
}

func defaultBase(dir string) (string, error) {
	if ref, err := git(dir, nil, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD"); err == nil && strings.TrimSpace(ref) != "" {
		return strings.TrimSpace(ref), nil
	}
	for _, candidate := range []string{"origin/main", "origin/master"} {
		if _, err := git(dir, nil, "rev-parse", "-q", "--verify", candidate+"^{commit}"); err == nil {
			return candidate, nil
		}
	}
	return "", errors.New("cannot find origin's default branch; pass --base <rev>")
}

func (r *repo) changes() ([]Change, error) {
	out, err := git(r.dir, nil, "diff", "--name-status", "--no-renames", "-z", r.mergeBase, "HEAD")
	if err != nil {
		return nil, err
	}
	fields := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	var changes []Change
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i] != "" {
			changes = append(changes, Change{Status: fields[i][0], Path: fields[i+1]})
		}
	}
	return changes, nil
}

func (r *repo) files(rev string, c *Config) (map[string]string, error) {
	out, err := git(r.dir, nil, "ls-tree", "-r", "-z", "--name-only", rev)
	if err != nil {
		return nil, err
	}
	var names []string
	for name := range strings.SplitSeq(strings.TrimRight(out, "\x00"), "\x00") {
		if name != "" && c.IsMigration(name) {
			names = append(names, name)
		}
	}
	files := map[string]string{}
	if len(names) == 0 {
		return files, nil
	}
	var in bytes.Buffer
	for _, name := range names {
		in.WriteString(rev + ":" + name + "\n")
	}
	body, err := git(r.dir, &in, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	reader := bufio.NewReader(strings.NewReader(body))
	for _, name := range names {
		header, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("git cat-file: %s: %w", name, err)
		}
		parts := strings.Fields(header)
		if len(parts) != 3 {
			return nil, fmt.Errorf("git cat-file: %s: %s", name, strings.TrimSpace(header))
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil {
			return nil, fmt.Errorf("git cat-file: %s: %w", name, err)
		}
		content := make([]byte, size+1)
		if _, err := io.ReadFull(reader, content); err != nil {
			return nil, fmt.Errorf("git cat-file: %s: %w", name, err)
		}
		files[name] = string(content[:size])
	}
	return files, nil
}

func git(dir string, stdin io.Reader, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
