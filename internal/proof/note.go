package proof

import (
	"fmt"
	"strings"
)

const (
	headerV1 = "atlas proof v1"
	headerV2 = "atlas proof v2"
)

type note struct {
	tree   string
	passes map[Level]string
	red    string
}

func parseNote(tree, body string) (note, bool) {
	n := note{tree: tree, passes: map[Level]string{}}
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) < 2 || lines[1] != "tree "+tree {
		return n, false
	}
	switch lines[0] {
	case headerV1:
		if len(lines) < 3 || lines[2] != "result pass" {
			return n, false
		}
		command := "unrecorded"
		if len(lines) > 3 && strings.HasPrefix(lines[3], "command ") && len(lines[3]) > len("command ") {
			command = strings.TrimPrefix(lines[3], "command ")
		}
		n.passes[Fast] = command
		return n, true
	case headerV2:
		for _, line := range lines[2:] {
			kind, rest, _ := strings.Cut(line, " ")
			switch kind {
			case "pass":
				name, command, _ := strings.Cut(rest, " ")
				level, err := ParseLevel(name)
				if err != nil || command == "" {
					return n, false
				}
				n.passes[level] = command
			case "red":
				if !strings.Contains(rest, " failed-before ") {
					return n, false
				}
				n.red = rest
			default:
				return n, false
			}
		}
		return n, true
	}
	return n, false
}

func (n note) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\ntree %s\n", headerV2, n.tree)
	for _, level := range Levels {
		if command, ok := n.passes[level]; ok {
			fmt.Fprintf(&b, "pass %s %s\n", level, command)
		}
	}
	if n.red != "" {
		fmt.Fprintf(&b, "red %s\n", n.red)
	}
	return b.String()
}

func (n note) passedAt(want Level) bool {
	for level := range n.passes {
		if level.atLeast(want) {
			return true
		}
	}
	return false
}

func readNote(dir, tree string) (note, bool) {
	body, err := git(dir, "notes", "--ref="+Ref, "show", tree)
	if err != nil {
		return note{tree: tree, passes: map[Level]string{}}, false
	}
	return parseNote(tree, body)
}

func writeNote(dir string, n note) error {
	_, err := git(dir, "notes", "--ref="+Ref, "add", "-f", "-m", n.String(), n.tree)
	return err
}
