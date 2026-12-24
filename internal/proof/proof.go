package proof

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	Ref         = "refs/notes/proof"
	TestCommand = ".atlas/test"
	header      = "atlas proof v1"
	remoteRef   = "refs/notes/proof-remote"
)

var (
	ErrDirty   = errors.New("the working tree has changes; commit them first, so the proof matches a tree a reviewer can see")
	ErrFailed  = errors.New("tests failed; no proof written")
	ErrNoProof = errors.New("no passing proof for this tree; run `atlas proof` and push " + Ref)
)

func Run(dir string, stdout, stderr io.Writer) (string, error) {
	status, err := git(dir, "status", "--porcelain")
	if err != nil {
		return "", err
	}
	if status != "" {
		return "", ErrDirty
	}
	command, err := testCommand(dir)
	if err != nil {
		return "", err
	}
	tree, err := treeOf(dir, "HEAD")
	if err != nil {
		return "", err
	}
	env, err := withoutRepositoryEnv(dir)
	if err != nil {
		return "", err
	}
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %w", ErrFailed, err)
	}
	note := fmt.Sprintf("%s\ntree %s\nresult pass\ncommand %s\n", header, tree, command)
	if _, err := git(dir, "notes", "--ref="+Ref, "add", "-f", "-m", note, tree); err != nil {
		return "", err
	}
	return tree, nil
}

func Verify(dir, rev string) (string, error) {
	tree, err := treeOf(dir, rev)
	if err != nil {
		return "", err
	}
	note, err := git(dir, "notes", "--ref="+Ref, "show", tree)
	if err != nil {
		return tree, ErrNoProof
	}
	lines := strings.Split(strings.TrimSpace(note), "\n")
	if len(lines) < 3 || lines[0] != header || lines[1] != "tree "+tree || lines[2] != "result pass" {
		return tree, ErrNoProof
	}
	return tree, nil
}

func Push(dir, remote string) error {
	if _, err := git(dir, "fetch", "-q", remote, "+"+Ref+":"+remoteRef); err == nil {
		if _, err := git(dir, "notes", "--ref="+Ref, "merge", "-q", "-s", "ours", remoteRef); err != nil {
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

func testCommand(dir string) (string, error) {
	body, err := os.ReadFile(filepath.Join(dir, TestCommand))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("no %s: write the command that runs this repository's tests there", TestCommand)
	}
	if err != nil {
		return "", err
	}
	command := strings.TrimSpace(string(body))
	if command == "" || strings.Contains(command, "\n") {
		return "", fmt.Errorf("%s must hold exactly one command line", TestCommand)
	}
	return command, nil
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
