package proof

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/squitoey/atlas/internal/checkout"
	"github.com/squitoey/atlas/internal/notes"
)

const (
	Ref         = "refs/notes/proof"
	TestCommand = ".atlas/test"
)

var (
	ErrDirty   = errors.New("the working tree has changes; commit them first, so the proof matches a tree a reviewer can see")
	ErrFailed  = errors.New("tests failed; no proof written")
	ErrNoProof = errors.New("no passing proof for this tree; run `atlas proof` and push " + Ref)
	ErrNoRed   = errors.New("no red proof for this tree; run `atlas proof red <test>...` and push " + Ref)
)

func Run(dir string, stdout, stderr io.Writer) (string, error) {
	outcome, err := RunLevel(dir, Fast, stdout, stderr)
	return outcome.Tree, err
}

func Verify(dir, rev string) (string, error) {
	return VerifyLevel(dir, rev, Fast)
}

func RunLevel(dir string, level Level, stdout, stderr io.Writer) (Outcome, error) {
	if err := requireClean(dir); err != nil {
		return Outcome{}, err
	}
	return ProveRev(dir, "HEAD", level, stdout, stderr)
}

type Outcome struct {
	Tree    string
	Skipped bool
}

func ProveRev(dir, rev string, level Level, stdout, stderr io.Writer) (Outcome, error) {
	commit, err := git(dir, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return Outcome{}, fmt.Errorf("%s is not a commit: %w", rev, err)
	}
	tree, err := treeOf(dir, commit)
	if err != nil {
		return Outcome{}, err
	}
	n, _ := readNote(dir, tree)
	if n.passedAt(level) {
		return Outcome{Tree: tree, Skipped: true}, nil
	}
	inPlace, err := isCheckedOut(dir, tree)
	if err != nil {
		return Outcome{}, err
	}
	var command string
	if inPlace {
		command, err = runLevelIn(dir, dir, level, stdout, stderr)
	} else {
		command, err = runLevelDetached(dir, commit, level, stdout, stderr)
	}
	if err != nil {
		return Outcome{}, err
	}
	n.passes[level] = command
	if err := writeNote(dir, n); err != nil {
		return Outcome{}, err
	}
	return Outcome{Tree: tree}, nil
}

func isCheckedOut(dir, tree string) (bool, error) {
	head, err := treeOf(dir, "HEAD")
	if err != nil {
		return false, err
	}
	if head != tree {
		return false, nil
	}
	status, err := git(dir, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return status == "", nil
}

func runLevelDetached(dir, commit string, level Level, stdout, stderr io.Writer) (command string, err error) {
	tree, err := checkout.Detached(dir, commit)
	if err != nil {
		return "", err
	}
	defer func() {
		if rmErr := tree.Remove(); err == nil {
			err = rmErr
		}
	}()
	return runLevelIn(dir, tree.Dir(), level, stdout, stderr)
}

func runLevelIn(repo, workdir string, level Level, stdout, stderr io.Writer) (string, error) {
	command, err := testCommand(workdir, level)
	if err != nil {
		return "", err
	}
	if err := runCommand(repo, workdir, command, stdout, stderr); err != nil {
		return "", fmt.Errorf("%w: %w", ErrFailed, err)
	}
	return command, nil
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

type Record struct {
	Tree   string
	Levels []Level
	Red    string
}

func Recorded(dir, rev string) (Record, error) {
	tree, err := treeOf(dir, rev)
	if err != nil {
		return Record{}, err
	}
	r := Record{Tree: tree}
	n, ok := readNote(dir, tree)
	if !ok {
		return r, nil
	}
	for _, level := range Levels {
		if _, passed := n.passes[level]; passed {
			r.Levels = append(r.Levels, level)
		}
	}
	r.Red = n.red
	return r, nil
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
	return notes.Push(dir, remote, Ref)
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
	return notes.Git(dir, args...)
}
