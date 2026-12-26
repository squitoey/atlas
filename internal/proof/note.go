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
	var v1, v2, v1Pass bool
	var trees, results, v1Commands []string
	for line := range strings.SplitSeq(strings.TrimSpace(body), "\n") {
		kind, rest, _ := strings.Cut(line, " ")
		switch {
		case line == headerV1:
			v1 = true
		case line == headerV2:
			v2 = true
		case kind == "tree":
			trees = append(trees, rest)
		case kind == "result":
			results = append(results, rest)
			v1Pass = rest == "pass"
		case kind == "command" && rest != "":
			v1Commands = append(v1Commands, rest)
		case kind == "pass":
			name, command, _ := strings.Cut(rest, " ")
			level, err := ParseLevel(name)
			if err != nil || command == "" {
				return n, false
			}
			if _, seen := n.passes[level]; !seen {
				n.passes[level] = command
			}
		case kind == "red":
			if !strings.Contains(rest, " failed-before ") {
				return n, false
			}
			if n.red == "" {
				n.red = rest
			}
		default:
			return n, false
		}
	}
	if len(trees) != 1 || trees[0] != tree || (!v1 && !v2) {
		return n, false
	}
	if !v1 && (len(results) > 0 || len(v1Commands) > 0) {
		return n, false
	}
	if v1 {
		if len(results) != 1 || !v1Pass {
			return n, false
		}
		if _, seen := n.passes[Fast]; !seen {
			command := "unrecorded"
			if len(v1Commands) > 0 {
				command = v1Commands[0]
			}
			n.passes[Fast] = command
		}
	}
	return n, true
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
