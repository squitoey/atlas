package verdict

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/squitoey/atlas/internal/notes"
)

const (
	Ref       = "refs/notes/verdict"
	ItemsRef  = "refs/notes/atlas-items"
	StopAfter = 2
)

var (
	ErrDirty     = errors.New("the working tree has changes; commit them first, so the verdict matches a tree a reviewer can see")
	ErrNoVerdict = errors.New("no verdict for this tree; a verdict on any other tree never counts, so review this tree and run `atlas verdict record`")
	ErrRejected  = errors.New("the latest verdict for this tree is rejected")
	ErrNoReasons = errors.New("the reasons file has no non-empty line; a verdict names its reasons")
)

func Record(dir, rev string, r Entry, reasonsFile string) (string, int, error) {
	if err := validWord(r.Item); err != nil {
		return "", 0, fmt.Errorf("item %w", err)
	}
	if err := validWord(r.By); err != nil {
		return "", 0, fmt.Errorf("by %w", err)
	}
	if _, err := ParseResult(string(r.Result)); err != nil {
		return "", 0, err
	}
	reasons, err := readReasons(reasonsFile)
	if err != nil {
		return "", 0, err
	}
	status, err := notes.Git(dir, "status", "--porcelain")
	if err != nil {
		return "", 0, err
	}
	if status != "" {
		return "", 0, ErrDirty
	}
	tree, err := treeOf(dir, rev)
	if err != nil {
		return "", 0, err
	}
	n, err := readNote(dir, tree)
	if err != nil {
		return tree, 0, err
	}
	r.Stamp = stamp(time.Now())
	r.Reasons = reasons
	n.records[r.Item] = r
	if _, err := notes.Git(dir, "notes", "--ref="+Ref, "add", "-f", "-m", n.String(), tree); err != nil {
		return tree, 0, err
	}
	if r.Result != Rejected {
		count, err := Rejections(dir, r.Item)
		return tree, count, err
	}
	count, err := addRejection(dir, r.Item, tree)
	return tree, count, err
}

func Verify(dir, rev, item string) (string, error) {
	if item != "" {
		if err := validWord(item); err != nil {
			return "", fmt.Errorf("item %w", err)
		}
	}
	tree, err := treeOf(dir, rev)
	if err != nil {
		return "", err
	}
	n, err := readNote(dir, tree)
	if err != nil {
		return tree, err
	}
	if item != "" {
		r, ok := n.records[item]
		if !ok {
			return tree, fmt.Errorf("item %s: %w", item, ErrNoVerdict)
		}
		if r.Result != Accepted {
			return tree, fmt.Errorf("item %s: %w by %s", item, ErrRejected, r.By)
		}
		return tree, nil
	}
	if len(n.records) == 0 {
		return tree, ErrNoVerdict
	}
	var rejected []string
	for id, r := range n.records {
		if r.Result != Accepted {
			rejected = append(rejected, id)
		}
	}
	if len(rejected) > 0 {
		slices.Sort(rejected)
		return tree, fmt.Errorf("item %s: %w", strings.Join(rejected, ", "), ErrRejected)
	}
	return tree, nil
}

func Entries(dir, rev string) (string, []Entry, error) {
	tree, err := treeOf(dir, rev)
	if err != nil {
		return "", nil, err
	}
	n, err := readNote(dir, tree)
	if err != nil {
		return tree, nil, err
	}
	entries := make([]Entry, 0, len(n.records))
	for _, item := range slices.Sorted(maps.Keys(n.records)) {
		entries = append(entries, n.records[item])
	}
	return tree, entries, nil
}

func Show(dir, rev string) (string, error) {
	tree, err := treeOf(dir, rev)
	if err != nil {
		return "", err
	}
	has, err := hasNote(dir, Ref, tree)
	if err != nil {
		return "", err
	}
	if !has {
		return "", fmt.Errorf("tree %s: %w", tree, ErrNoVerdict)
	}
	return notes.Git(dir, "notes", "--ref="+Ref, "show", tree)
}

func Push(dir, remote string) error {
	return notes.Push(dir, remote, Ref, ItemsRef)
}

func Fetch(dir, remote string) error {
	return notes.Fetch(dir, remote, Ref, ItemsRef)
}

func readReasons(path string) ([]string, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var reasons []string
	for line := range strings.SplitSeq(string(body), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			reasons = append(reasons, line)
		}
	}
	if len(reasons) == 0 {
		return nil, ErrNoReasons
	}
	if len(reasons) > maxReasons {
		return nil, fmt.Errorf("the reasons file has %d lines; a verdict holds at most %d", len(reasons), maxReasons)
	}
	return reasons, nil
}

func readNote(dir, tree string) (note, error) {
	has, err := hasNote(dir, Ref, tree)
	if err != nil || !has {
		return note{tree: tree, records: map[string]Entry{}}, err
	}
	body, err := notes.Git(dir, "notes", "--ref="+Ref, "show", tree)
	if err != nil {
		return note{}, err
	}
	return parseNote(tree, body)
}

func hasNote(dir, ref, object string) (bool, error) {
	listed, err := notes.Git(dir, "notes", "--ref="+ref, "list")
	if err != nil {
		return false, err
	}
	for line := range strings.SplitSeq(listed, "\n") {
		if _, annotated, ok := strings.Cut(line, " "); ok && annotated == object {
			return true, nil
		}
	}
	return false, nil
}

func treeOf(dir, rev string) (string, error) {
	return notes.Git(dir, "rev-parse", "--verify", rev+"^{tree}")
}
