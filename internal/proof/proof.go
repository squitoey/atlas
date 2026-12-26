package proof

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const (
	Ref         = "refs/notes/proof"
	TestCommand = ".atlas/test"
	remoteRef   = "refs/notes/proof-remote"
)

var (
	ErrDirty   = errors.New("the working tree has changes; commit them first, so the proof matches a tree a reviewer can see")
	ErrFailed  = errors.New("tests failed; no proof written")
	ErrNoProof = errors.New("no passing proof for this tree; run `atlas proof` and push " + Ref)
	ErrNoRed   = errors.New("no red proof for this tree; run `atlas proof red <test>...` and push " + Ref)
)

func Run(dir string, stdout, stderr io.Writer) (string, error) {
	return RunLevel(dir, Fast, stdout, stderr)
}

func Verify(dir, rev string) (string, error) {
	return VerifyLevel(dir, rev, Fast)
}

func RunLevel(dir string, level Level, stdout, stderr io.Writer) (string, error) {
	if err := requireClean(dir); err != nil {
		return "", err
	}
	command, err := testCommand(dir, level)
	if err != nil {
		return "", err
	}
	tree, err := treeOf(dir, "HEAD")
	if err != nil {
		return "", err
	}
	if err := runCommand(dir, dir, command, stdout, stderr); err != nil {
		return "", fmt.Errorf("%w: %w", ErrFailed, err)
	}
	n, _ := readNote(dir, tree)
	n.passes[level] = command
	if err := writeNote(dir, n); err != nil {
		return "", err
	}
	return tree, nil
}

func VerifyLevel(dir, rev string, level Level) (string, error) {
	tree, err := treeOf(dir, rev)
	if err != nil {
		return "", err
	}
	n, ok := readNote(dir, tree)
	if !ok || !n.passedAt(level) {
		return tree, fmt.Errorf("%w; it needs a pass at level %s or higher", ErrNoProof, level)
	}
	return tree, nil
}

func VerifyRed(dir, rev string) (string, error) {
	tree, err := treeOf(dir, rev)
	if err != nil {
		return "", err
	}
	n, ok := readNote(dir, tree)
	if !ok || n.red == "" {
		return tree, ErrNoRed
	}
	return tree, nil
}

func requireClean(dir string) error {
	status, err := git(dir, "status", "--porcelain")
	if err != nil {
		return err
	}
	if status != "" {
		return ErrDirty
	}
	return nil
}

func runCommand(repo, workdir, command string, stdout, stderr io.Writer) error {
	env, err := withoutRepositoryEnv(repo)
	if err != nil {
		return err
	}
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = workdir
	cmd.Env = env
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

func Push(dir, remote string) error {
	if _, err := git(dir, "fetch", "-q", remote, "+"+Ref+":"+remoteRef); err == nil {
		if _, err := git(dir, "notes", "--ref="+Ref, "merge", "-q", "-s", "cat_sort_uniq", remoteRef); err != nil {
			return err
		}
	}
	_, err := git(dir, "push", "-q", "--no-verify", remote, Ref+":"+Ref)
	return err
}

func Fetch(dir, remote string) error {
	_, err := git(dir, "fetch", "-q", remote, "+"+Ref+":"+Ref)
	return err
}

func withoutRepositoryEnv(dir string) ([]string, error) {
	names, err := git(dir, "rev-parse", "--local-env-vars")
	if err != nil {
		return nil, err
	}
	local := strings.Fields(names)
	env := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(local, name) {
			env = append(env, kv)
		}
	}
	return env, nil
}

func treeOf(dir, rev string) (string, error) {
	return git(dir, "rev-parse", rev+"^{tree}")
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}
