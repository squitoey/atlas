package verdict

import (
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"

	"github.com/squitoey/atlas/internal/notes"
)

const itemsHeader = "atlas item "

var ErrItemsMalformed = errors.New("the item's rejection note is malformed, so its count cannot be trusted; inspect " + ItemsRef)

func Rejections(dir, item string) (int, error) {
	trees, _, err := readRejections(dir, item)
	return len(trees), err
}

func addRejection(dir, item, tree string) (int, error) {
	trees, object, err := readRejections(dir, item)
	if err != nil {
		return 0, err
	}
	trees[tree] = true
	var b strings.Builder
	b.WriteString(itemsHeader + item + "\n")
	for _, t := range slices.Sorted(maps.Keys(trees)) {
		fmt.Fprintf(&b, "rejected %s\n", t)
	}
	if _, err := notes.Git(dir, "notes", "--ref="+ItemsRef, "add", "-f", "-m", b.String(), object); err != nil {
		return 0, err
	}
	return len(trees), nil
}

func readRejections(dir, item string) (map[string]bool, string, error) {
	if err := validWord(item); err != nil {
		return nil, "", fmt.Errorf("item %w", err)
	}
	object, err := itemObject(dir, item)
	if err != nil {
		return nil, "", err
	}
	trees := map[string]bool{}
	has, err := hasNote(dir, ItemsRef, object)
	if err != nil || !has {
		return trees, object, err
	}
	body, err := notes.Git(dir, "notes", "--ref="+ItemsRef, "show", object)
	if err != nil {
		return nil, "", err
	}
	headed := false
	for line := range strings.SplitSeq(body, "\n") {
		kind, rest, _ := strings.Cut(line, " ")
		switch {
		case line == itemsHeader+item:
			headed = true
		case kind == "rejected" && rest != "" && validWord(rest) == nil:
			trees[rest] = true
		default:
			return nil, "", ErrItemsMalformed
		}
	}
	if !headed {
		return nil, "", ErrItemsMalformed
	}
	return trees, object, nil
}

func itemObject(dir, item string) (string, error) {
	cmd := exec.Command("git", "hash-object", "-w", "--stdin")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(itemsHeader + item + "\n")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git hash-object: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
