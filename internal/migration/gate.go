package migration

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squitoey/atlas/internal/repoconfig"
	"github.com/squitoey/atlas/internal/schema"
)

type Change struct {
	Status byte
	Path   string
}

type Gate struct {
	Config       *Config
	Changes      []Change
	BaseFiles    map[string]string
	HeadFiles    map[string]string
	Debt         *schema.Debt
	Glossary     []schema.Term
	GlossaryPath string
	EvidenceDir  string
}

func Open(root, base string) (*Gate, error) {
	config, err := Load(root)
	if err != nil || config == nil {
		return nil, err
	}
	g := &Gate{Config: config}
	if err := g.loadSidecars(root); err != nil {
		return nil, err
	}
	repo, err := openRepo(root, base)
	if err != nil {
		return nil, err
	}
	if g.Changes, err = repo.changes(); err != nil {
		return nil, err
	}
	if g.BaseFiles, err = repo.files(repo.mergeBase, config); err != nil {
		return nil, err
	}
	if g.HeadFiles, err = repo.files("HEAD", config); err != nil {
		return nil, err
	}
	return g, nil
}

func (g *Gate) loadSidecars(root string) error {
	body, err := os.ReadFile(filepath.Join(root, schema.DebtPath))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		debt, err := schema.ParseDebt(string(body))
		if err != nil {
			return err
		}
		g.Debt = &debt
	}
	if g.EvidenceDir, err = repoconfig.EvidenceDir(root); err != nil {
		return err
	}
	glossary, err := repoconfig.GlossaryFile(root)
	if err != nil || glossary == "" {
		return err
	}
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(glossary)))
	if err != nil {
		return fmt.Errorf("%s names %s: %w", repoconfig.GlossaryConfig, glossary, err)
	}
	g.Glossary, g.GlossaryPath = schema.ParseGlossary(string(text)), glossary
	return nil
}

func (g *Gate) Touched() bool {
	return slices.ContainsFunc(g.Changes, func(c Change) bool { return g.Config.IsMigration(c.Path) })
}

func (g *Gate) Census() schema.Census {
	c := schema.TakeCensus(g.Config.Schema(g.BaseFiles), g.Config.Schema(g.HeadFiles), g.Glossary)
	c.GlossaryPath = g.GlossaryPath
	return c
}

func (g *Gate) Refusals(census schema.Census) []string {
	var out []string
	var added []string
	for _, c := range g.Changes {
		switch {
		case g.Config.IsMigration(c.Path) && c.Status == 'A':
			added = append(added, c.Path)
		case g.Config.IsMigration(c.Path):
			out = append(out, fmt.Sprintf("%s changes an existing migration (status %c); only new migration files are allowed, so write a new migration instead", c.Path, c.Status))
		case g.isEvidence(c.Path):
		case !g.Config.IsTest(c.Path):
			out = append(out, c.Path+" is neither a migration nor a migration test; a migration ships alone, and the code that uses it in a later change")
		}
	}
	out = append(out, g.versionRefusals(added)...)
	if g.Config.Rollback != nil {
		for _, name := range added {
			if !g.Config.Rollback.MatchString(g.HeadFiles[name]) {
				out = append(out, fmt.Sprintf("%s has no rollback matching %q; every new migration must be reversible", name, g.Config.Rollback.String()))
			}
		}
	}
	return append(out, g.debtRefusals(census)...)
}

func (g *Gate) isEvidence(name string) bool {
	return g.EvidenceDir != "" && strings.HasPrefix(name, g.EvidenceDir+"/")
}

func (g *Gate) versionRefusals(added []string) []string {
	var out []string
	var highest Version
	highestPath := ""
	for name := range g.BaseFiles {
		if v, ok := g.Config.VersionOf(name); ok && v.Compare(highest) > 0 {
			highest, highestPath = v, name
		}
	}
	seen := map[string]string{}
	for _, name := range added {
		v, ok := g.Config.VersionOf(name)
		if !ok {
			out = append(out, fmt.Sprintf("%s has no version matching %q", name, g.Config.Version.String()))
			continue
		}
		if highestPath != "" && v.Compare(highest) <= 0 {
			out = append(out, fmt.Sprintf("%s has version %s, not above the base's highest version %s (%s); migrations run in version order", name, v, highest, highestPath))
		}
		key := v.String()
		if other, dup := seen[key]; dup {
			out = append(out, fmt.Sprintf("%s and %s share version %s", other, name, key))
		}
		seen[key] = name
	}
	return out
}

func (g *Gate) debtRefusals(census schema.Census) []string {
	if g.Debt == nil {
		return nil
	}
	var out []string
	for _, s := range census.Subjects {
		if s.Column != "" {
			continue
		}
		best, ok := census.Best(s.Table.Name)
		if !ok || best.Score < schema.CloseMatch {
			continue
		}
		if group, inDebt := g.Debt.GroupOf(best.Table); inDebt {
			out = append(out, fmt.Sprintf("new table %s is closest to %s (score %.2f), in schema-debt group %s; a migration may not add to a debt group", s.Table.Name, best.Table, best.Score, group))
		}
	}
	return out
}
