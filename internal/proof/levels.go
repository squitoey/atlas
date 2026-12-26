package proof

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Level string

const (
	Fast Level = "fast"
	Full Level = "full"
	Deep Level = "deep"
)

var Levels = []Level{Fast, Full, Deep}

func ParseLevel(s string) (Level, error) {
	l := Level(s)
	if !slices.Contains(Levels, l) {
		return "", fmt.Errorf("unknown level %q: use fast, full or deep", s)
	}
	return l, nil
}

func (l Level) atLeast(want Level) bool {
	return slices.Index(Levels, l) >= slices.Index(Levels, want)
}

func testCommand(dir string, level Level) (string, error) {
	body, err := os.ReadFile(filepath.Join(dir, TestCommand))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("no %s: write the command that runs this repository's tests there", TestCommand)
	}
	if err != nil {
		return "", err
	}
	commands, err := parseTestCommands(string(body))
	if err != nil {
		return "", err
	}
	return commands[level], nil
}

func parseTestCommands(body string) (map[Level]string, error) {
	var lines []string
	for line := range strings.SplitSeq(body, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("%s is empty: write one command line, or one `fast`, `full` and `deep` line each", TestCommand)
	}
	first, _, _ := strings.Cut(lines[0], " ")
	if len(lines) == 1 && !slices.Contains(Levels, Level(first)) {
		return map[Level]string{Fast: lines[0], Full: lines[0], Deep: lines[0]}, nil
	}
	commands := map[Level]string{}
	for _, line := range lines {
		name, command, _ := strings.Cut(line, " ")
		level := Level(name)
		command = strings.TrimSpace(command)
		switch {
		case !slices.Contains(Levels, level):
			return nil, fmt.Errorf("%s: line %q does not start with fast, full or deep; a file of more than one line names a command per level", TestCommand, line)
		case command == "":
			return nil, fmt.Errorf("%s: the %s line has no command", TestCommand, level)
		case commands[level] != "":
			return nil, fmt.Errorf("%s names the %s level twice", TestCommand, level)
		}
		commands[level] = command
	}
	for _, level := range Levels {
		if commands[level] == "" {
			return nil, fmt.Errorf("%s names no %s command; with levels, name fast, full and deep, each on its own line", TestCommand, level)
		}
	}
	return commands, nil
}
