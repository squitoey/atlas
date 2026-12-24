package gitscan

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type Text struct {
	Where string
	Line  int
	Body  string
}

func Staged(dir string) ([]Text, error) {
	names, err := git(dir, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR")
	if err != nil {
		return nil, err
	}
	var texts []Text
	for name := range strings.SplitSeq(strings.TrimRight(names, "\x00"), "\x00") {
		if name == "" {
			continue
		}
		texts = append(texts, Text{Where: "path " + name, Line: 1, Body: name})
		body, err := git(dir, "show", ":"+name)
		if err != nil {
			return nil, err
		}
		texts = append(texts, Text{Where: name, Line: 1, Body: body})
	}
	return texts, nil
}

func Files(dir string) ([]string, error) {
	out, err := git(dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var names []string
	for name := range strings.SplitSeq(strings.TrimRight(out, "\x00"), "\x00") {
		if name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

func History(dir string) ([]Text, error) {
	messages, err := git(dir, "log", "--all", "--format=%H%x1f%B%x1e")
	if err != nil {
		return nil, err
	}
	var texts []Text
	for record := range strings.SplitSeq(messages, "\x1e") {
		sha, body, ok := strings.Cut(strings.TrimLeft(record, "\n"), "\x1f")
		if ok {
			texts = append(texts, Text{Where: short(sha) + " message", Line: 1, Body: body})
		}
	}
	patches, err := git(dir, "log", "--all", "-p", "-U0", "--no-color", "--no-ext-diff", "--format=%x1e%H")
	if err != nil {
		return nil, err
	}
	for record := range strings.SplitSeq(patches, "\x1e") {
		texts = append(texts, addedLines(record)...)
	}
	return texts, nil
}

func addedLines(record string) []Text {
	sha, patch, _ := strings.Cut(record, "\n")
	var texts []Text
	path := ""
	line := 0
	for row := range strings.Lines(patch) {
		row = strings.TrimSuffix(row, "\n")
		switch {
		case strings.HasPrefix(row, "+++ "):
			path = strings.TrimPrefix(strings.TrimPrefix(row, "+++ "), "b/")
			texts = append(texts, Text{Where: short(sha) + " path " + path, Line: 1, Body: path})
		case strings.HasPrefix(row, "@@ "):
			line = hunkStart(row)
		case strings.HasPrefix(row, "+"):
			texts = append(texts, Text{Where: short(sha) + " " + path, Line: line, Body: row[1:]})
			line++
		}
	}
	return texts
}

func hunkStart(header string) int {
	_, after, ok := strings.Cut(header, " +")
	if !ok {
		return 0
	}
	start, _, _ := strings.Cut(after, " ")
	start, _, _ = strings.Cut(start, ",")
	n, err := strconv.Atoi(start)
	if err != nil {
		return 0
	}
	return n
}

func short(sha string) string {
	return sha[:min(len(sha), 12)]
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
