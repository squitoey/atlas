package stage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/squitoey/atlas/internal/checkout"
	"github.com/squitoey/atlas/internal/gates"
	"github.com/squitoey/atlas/internal/migration"
	"github.com/squitoey/atlas/internal/notes"
	"github.com/squitoey/atlas/internal/proof"
	"github.com/squitoey/atlas/internal/repoconfig"
	"github.com/squitoey/atlas/internal/verdict"
)

type Verdict struct {
	Item    string   `json:"item"`
	Result  string   `json:"result"`
	By      string   `json:"by"`
	Reasons []string `json:"reasons"`
}

type Evidence struct {
	PR          int           `json:"pr"`
	URL         string        `json:"url"`
	Head        string        `json:"head"`
	Tree        string        `json:"tree"`
	Levels      []proof.Level `json:"levels"`
	Red         string        `json:"red,omitempty"`
	Verdicts    []Verdict     `json:"verdicts"`
	Folder      string        `json:"folder,omitempty"`
	Census      string        `json:"census,omitempty"`
	Prosecution string        `json:"prosecution,omitempty"`
	Files       []string      `json:"files"`
	Markdown    string        `json:"markdown"`
	repoURL     string
}

var images = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg"}

func (s *Stager) PREvidence(ctx context.Context, ref string) (ev Evidence, err error) {
	pr, err := s.client.PullRequest(ctx, ref)
	if err != nil {
		return Evidence{}, err
	}
	if err := s.fetch("refs/pull/"+strconv.Itoa(pr.Number)+"/head", pr.HeadSHA); err != nil {
		return Evidence{}, err
	}
	if _, err := notes.Git(s.dir, "fetch", "-q", gates.Remote, "+refs/heads/"+pr.BaseRef+":refs/remotes/"+gates.Remote+"/"+pr.BaseRef); err != nil {
		return Evidence{}, err
	}
	if err := s.fetchNotes(); err != nil {
		return Evidence{}, err
	}
	ev = Evidence{Levels: []proof.Level{}, Verdicts: []Verdict{}, Files: []string{}, PR: pr.Number, URL: pr.URL, Head: pr.HeadSHA, repoURL: strings.TrimSuffix(pr.URL, "/pull/"+strconv.Itoa(pr.Number))}
	rec, err := proof.Recorded(s.dir, pr.HeadSHA)
	if err != nil {
		return Evidence{}, err
	}
	ev.Tree, ev.Levels, ev.Red = rec.Tree, append(ev.Levels, rec.Levels...), rec.Red
	_, entries, err := verdict.Entries(s.dir, pr.HeadSHA)
	if err != nil {
		return Evidence{}, err
	}
	for _, e := range entries {
		ev.Verdicts = append(ev.Verdicts, Verdict{Item: e.Item, Result: string(e.Result), By: e.By, Reasons: e.Reasons})
	}
	checkout, err := checkout.Detached(s.dir, pr.HeadSHA)
	if err != nil {
		return Evidence{}, err
	}
	defer func() {
		if rmErr := checkout.Remove(); err == nil {
			err = rmErr
		}
	}()
	if err := ev.readFolder(s.dir, checkout.Dir(), pr); err != nil {
		return Evidence{}, err
	}
	ev.Markdown = ev.markdown()
	return ev, nil
}

func (ev *Evidence) readFolder(repo, headDir string, pr gates.PR) error {
	folder, err := repoconfig.EvidenceDir(headDir)
	if err != nil || folder == "" {
		return err
	}
	ev.Folder = folder
	for _, name := range []string{migration.CensusReport, gates.Prosecution} {
		p := folder + "/" + name
		_, err := os.Stat(filepath.Join(headDir, filepath.FromSlash(p)))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return err
		case name == gates.Prosecution:
			ev.Prosecution = p
		default:
			ev.Census = p
		}
	}
	base, err := notes.Git(repo, "merge-base", pr.BaseSHA, pr.HeadSHA)
	if err != nil {
		return err
	}
	changed, err := notes.Git(repo, "diff", "--name-only", "--diff-filter=AMR", base, pr.HeadSHA, "--", folder+"/")
	if err != nil {
		return err
	}
	ev.Files = strings.Fields(changed)
	return nil
}

func (ev Evidence) link(p string) string {
	return ev.repoURL + "/blob/" + ev.Head + "/" + p
}

func (ev Evidence) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Evidence\n\nRead from the notes at head `%s` (tree `%s`) by `atlas stage --pr-evidence %d`.\n\n", short(ev.Head), short(ev.Tree), ev.PR)
	if len(ev.Levels) == 0 {
		b.WriteString("- **Proof**: none recorded on this tree.\n")
	} else {
		levels := make([]string, 0, len(ev.Levels))
		for _, l := range ev.Levels {
			levels = append(levels, string(l))
		}
		fmt.Fprintf(&b, "- **Proof**: %s passed on this tree.\n", strings.Join(levels, ", "))
	}
	if ev.Red != "" {
		tests, before, _ := strings.Cut(ev.Red, " failed-before ")
		fmt.Fprintf(&b, "- **Red**: `%s` failed before the fix, on tree `%s`.\n", tests, short(before))
	}
	if len(ev.Verdicts) == 0 {
		b.WriteString("- **Verdict**: none recorded on this tree.\n")
	}
	for _, v := range ev.Verdicts {
		fmt.Fprintf(&b, "- **Verdict**: `%s` %s by %s.\n", v.Item, v.Result, v.By)
		for _, r := range v.Reasons {
			fmt.Fprintf(&b, "  - %s\n", r)
		}
	}
	if ev.Census != "" {
		fmt.Fprintf(&b, "- **Migration census**: [%s](%s)\n", ev.Census, ev.link(ev.Census))
	}
	if ev.Prosecution != "" {
		fmt.Fprintf(&b, "- **Migration prosecution**: [%s](%s)\n", ev.Prosecution, ev.link(ev.Prosecution))
	}
	switch {
	case ev.Folder == "":
		fmt.Fprintf(&b, "- **Files**: no %s names an evidence folder.\n", repoconfig.EvidenceConfig)
	case len(ev.Files) == 0:
		fmt.Fprintf(&b, "- **Files**: this change adds nothing under `%s/`.\n", ev.Folder)
	default:
		fmt.Fprintf(&b, "- **Files** under `%s/`:\n", ev.Folder)
	}
	for _, f := range ev.Files {
		if isImage(f) {
			fmt.Fprintf(&b, "  - %s\n\n    ![%s](%s?raw=true)\n", f, f, ev.link(f))
		} else {
			fmt.Fprintf(&b, "  - [%s](%s)\n", f, ev.link(f))
		}
	}
	return b.String()
}

func isImage(p string) bool {
	return slices.Contains(images, strings.ToLower(path.Ext(p)))
}
