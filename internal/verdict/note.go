package verdict

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	header      = "atlas verdict v1"
	stampLayout = "20060102T150405.000000000Z"
	maxReasons  = 9999
)

type Result string

const (
	Accepted Result = "accepted"
	Rejected Result = "rejected"
)

func ParseResult(s string) (Result, error) {
	r := Result(s)
	if r != Accepted && r != Rejected {
		return "", fmt.Errorf("unknown result %q: use accepted or rejected", s)
	}
	return r, nil
}

type Entry struct {
	Item    string
	Stamp   string
	Result  Result
	By      string
	Reasons []string
}

type note struct {
	tree    string
	records map[string]Entry
}

var ErrMalformed = errors.New("the verdict note is malformed, so no verdict on this tree counts; inspect it with `atlas verdict show`")

type recordKey struct{ item, stamp string }

type recordLines struct {
	results []Result
	bys     []string
	reasons map[int]string
}

func (p *recordLines) add(kind, value string) error {
	switch kind {
	case "result":
		r, err := ParseResult(value)
		if err != nil {
			return ErrMalformed
		}
		p.results = append(p.results, r)
	case "by":
		if validWord(value) != nil {
			return ErrMalformed
		}
		p.bys = append(p.bys, value)
	case "reason":
		number, text, _ := strings.Cut(value, " ")
		i, err := strconv.Atoi(number)
		if err != nil || len(number) != 4 || strings.TrimSpace(text) == "" {
			return ErrMalformed
		}
		if old, seen := p.reasons[i]; seen && old != text {
			return ErrMalformed
		}
		p.reasons[i] = text
	default:
		return ErrMalformed
	}
	return nil
}

func parseNote(tree, body string) (note, error) {
	n := note{tree: tree, records: map[string]Entry{}}
	var trees []string
	var headed bool
	parts := map[recordKey]*recordLines{}
	for line := range strings.SplitSeq(strings.TrimSpace(body), "\n") {
		kind, rest, _ := strings.Cut(line, " ")
		switch {
		case line == header:
			headed = true
		case kind == "tree":
			trees = append(trees, rest)
		case kind == "item":
			fields := strings.SplitN(rest, " ", 4)
			if len(fields) != 4 || validWord(fields[0]) != nil || !validStamp(fields[1]) {
				return n, ErrMalformed
			}
			k := recordKey{fields[0], fields[1]}
			p := parts[k]
			if p == nil {
				p = &recordLines{reasons: map[int]string{}}
				parts[k] = p
			}
			if err := p.add(fields[2], fields[3]); err != nil {
				return n, err
			}
		default:
			return n, ErrMalformed
		}
	}
	if !headed || len(trees) != 1 || trees[0] != tree {
		return n, ErrMalformed
	}
	for k, p := range parts {
		if len(p.results) != 1 || len(p.bys) != 1 || len(p.reasons) == 0 {
			return n, ErrMalformed
		}
		r := Entry{Item: k.item, Stamp: k.stamp, Result: p.results[0], By: p.bys[0]}
		for _, i := range slices.Sorted(maps.Keys(p.reasons)) {
			r.Reasons = append(r.Reasons, p.reasons[i])
		}
		if old, ok := n.records[k.item]; !ok || old.Stamp < r.Stamp {
			n.records[k.item] = r
		}
	}
	return n, nil
}

func (n note) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\ntree %s\n", header, n.tree)
	for _, item := range slices.Sorted(maps.Keys(n.records)) {
		r := n.records[item]
		prefix := "item " + r.Item + " " + r.Stamp + " "
		fmt.Fprintf(&b, "%sresult %s\n%sby %s\n", prefix, r.Result, prefix, r.By)
		for i, reason := range r.Reasons {
			fmt.Fprintf(&b, "%sreason %04d %s\n", prefix, i+1, reason)
		}
	}
	return b.String()
}

func validWord(s string) error {
	if s == "" || strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return fmt.Errorf("%q must be one word with no spaces or control characters", s)
	}
	return nil
}

func validStamp(s string) bool {
	_, err := time.Parse(stampLayout, s)
	return err == nil && len(s) == len(stampLayout)
}

func stamp(t time.Time) string {
	return t.UTC().Format(stampLayout)
}
