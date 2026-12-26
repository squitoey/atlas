package stage

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/squitoey/atlas/internal/checkout"
	"github.com/squitoey/atlas/internal/claims"
	"github.com/squitoey/atlas/internal/gates"
	"github.com/squitoey/atlas/internal/lint"
	"github.com/squitoey/atlas/internal/lint/baseline"
	"github.com/squitoey/atlas/internal/lint/rule"
	"github.com/squitoey/atlas/internal/notes"
	"github.com/squitoey/atlas/internal/proof"
	"github.com/squitoey/atlas/internal/repoconfig"
	"github.com/squitoey/atlas/internal/verdict"
)

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func (s *Stager) fetchNotes() error {
	if s.fetched {
		return nil
	}
	if err := notes.Fetch(s.dir, gates.Remote, proof.Ref); err != nil {
		return err
	}
	if err := verdict.Fetch(s.dir, gates.Remote); err != nil {
		return err
	}
	s.fetched = true
	return nil
}

func (s *Stager) fetch(ref, want string) error {
	if _, err := notes.Git(s.dir, "fetch", "-q", gates.Remote, ref); err != nil {
		return err
	}
	got, err := notes.Git(s.dir, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return err
	}
	if want != "" && got != want {
		return fmt.Errorf("%s moved from %s to %s while atlas stage read it; run it again", ref, short(want), short(got))
	}
	return nil
}

type head struct {
	sha string
	dir string
	pr  *gates.PR
}

func (s *Stager) resolveHead(ctx context.Context, l link) (head, error) {
	switch {
	case l.open != nil:
		pr, err := s.client.PullRequest(ctx, strconv.Itoa(l.open.Number))
		if err != nil {
			return head{}, err
		}
		if err := s.fetch("refs/pull/"+strconv.Itoa(pr.Number)+"/head", pr.HeadSHA); err != nil {
			return head{}, err
		}
		return head{sha: pr.HeadSHA, pr: &pr}, nil
	case l.branch != nil:
		if err := s.fetch("refs/heads/"+l.branch.Name, l.branch.SHA); err != nil {
			return head{}, err
		}
		return head{sha: l.branch.SHA}, nil
	}
	return head{}, nil
}

func (s *Stager) headOf(ctx context.Context, r *Report, l link) (out []Gate, err error) {
	h, err := s.resolveHead(ctx, l)
	if err != nil {
		return nil, err
	}
	if h.sha == "" {
		first := Gate{Name: GateBuild, Skill: SkillTDD}
		if r.Kind == Bug {
			first = Gate{Name: GateRed, Skill: SkillTDD}
		}
		first.Reason = fmt.Sprintf("no open pull request that closes %s and no branch atlas/%d-* or feature/%d", r.Issue, r.Issue.Number, r.Issue.Number)
		return []Gate{first}, nil
	}
	r.Head = h.sha
	if h.pr != nil {
		r.PR = h.pr.Number
	}
	if err := s.fetchNotes(); err != nil {
		return nil, err
	}
	checkout, err := checkout.Detached(s.dir, h.sha)
	if err != nil {
		return nil, err
	}
	defer func() {
		if rmErr := checkout.Remove(); err == nil {
			err = rmErr
		}
	}()
	h.dir = checkout.Dir()
	steps := []func(context.Context, head) (Gate, error){s.build, s.prove, s.review, s.ship}
	if r.Kind == Bug {
		steps = append([]func(context.Context, head) (Gate, error){s.red}, steps...)
	}
	for _, step := range steps {
		g, err := step(ctx, h)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
		if !g.OK {
			return out, nil
		}
	}
	return append(out, Gate{Name: GateMerge, Skill: SkillMerge, Reason: "every gate holds at " + short(h.sha)}), nil
}

func (s *Stager) red(_ context.Context, h head) (Gate, error) {
	tree, err := proof.VerifyRed(s.dir, h.sha)
	if errors.Is(err, proof.ErrNoRed) {
		return Gate{Name: GateRed, Skill: SkillTDD, Reason: fmt.Sprintf("tree %s has no red proof; write the test that fails before the fix and run atlas proof red", short(tree))}, nil
	}
	if err != nil {
		return Gate{}, err
	}
	return Gate{Name: GateRed, OK: true, Reason: "tree " + short(tree) + " has a red proof"}, nil
}

func (s *Stager) build(_ context.Context, h head) (Gate, error) {
	findings, err := lintAt(h.dir)
	if err != nil {
		return Gate{}, err
	}
	if len(findings) > 0 {
		return Gate{Name: GateBuild, Skill: SkillTDD, Reason: fmt.Sprintf("atlas lint at %s: %s", short(h.sha), strings.Join(findings, "; "))}, nil
	}
	tree, err := proof.VerifyLevel(s.dir, h.sha, proof.Fast)
	if errors.Is(err, proof.ErrNoProof) {
		return Gate{Name: GateBuild, Skill: SkillTDD, Reason: fmt.Sprintf("tree %s has no fast proof; run atlas proof", short(tree))}, nil
	}
	if err != nil {
		return Gate{}, err
	}
	return Gate{Name: GateBuild, OK: true, Reason: fmt.Sprintf("lint clean and tree %s passed fast", short(tree))}, nil
}

func lintAt(dir string) ([]string, error) {
	all, err := lint.Run(dir)
	if err != nil {
		return nil, err
	}
	var kept []rule.Finding
	for _, f := range all {
		if !f.Notice {
			kept = append(kept, f)
		}
	}
	base, found, err := baseline.Read(dir)
	if err != nil {
		return nil, err
	}
	if found {
		kept, _ = baseline.Compare(base, kept)
	}
	findings := make([]string, 0, len(kept))
	for _, f := range kept {
		findings = append(findings, fmt.Sprintf("%s:%d %s", f.Path, f.Line, f.Rule))
	}
	return findings, nil
}

func (s *Stager) proveLevel(ctx context.Context, h head) (proof.Level, string, error) {
	if h.pr == nil {
		return proof.Full, "no pull request yet, so full", nil
	}
	body, found, err := s.client.File(ctx, s.repo, gates.MergeConfig)
	if err != nil {
		return "", "", err
	}
	policy := gates.Policy{Method: "squash"}
	if found {
		if policy, err = gates.ParsePolicy(body); err != nil {
			return "", "", err
		}
	}
	level, why := policy.Level(h.pr.BaseRef, h.pr.DefaultBranch)
	return level, why, nil
}

func (s *Stager) prove(ctx context.Context, h head) (Gate, error) {
	level, why, err := s.proveLevel(ctx, h)
	if err != nil {
		return Gate{}, err
	}
	tree, err := proof.VerifyLevel(s.dir, h.sha, level)
	if errors.Is(err, proof.ErrNoProof) {
		return Gate{Name: GateProve, Skill: SkillVerify, Reason: fmt.Sprintf("tree %s has no %s proof (%s); run atlas proof --level %s and record the real-app evidence", short(tree), level, why, level)}, nil
	}
	if err != nil {
		return Gate{}, err
	}
	if h.pr == nil {
		return Gate{Name: GateProve, OK: true, Reason: fmt.Sprintf("tree %s passed %s; claims are checked once the pull request body exists", short(tree), level)}, nil
	}
	found, err := claimsAt(h)
	if err != nil {
		return Gate{}, err
	}
	if len(found) > 0 {
		return Gate{Name: GateProve, Skill: SkillVerify, Reason: "pull request body: " + strings.Join(found, "; ")}, nil
	}
	return Gate{Name: GateProve, OK: true, Reason: fmt.Sprintf("tree %s passed %s and every claim of breadth lists its cases", short(tree), level)}, nil
}

func claimsAt(h head) ([]string, error) {
	evidence, err := repoconfig.EvidenceDir(h.dir)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, f := range claims.Check([]byte(h.pr.Body), claims.Options{Root: h.dir, EvidenceDir: evidence}) {
		found = append(found, fmt.Sprintf("line %d: %q lacks the cases checked", f.Line, f.Phrase))
	}
	return found, nil
}

func (s *Stager) review(_ context.Context, h head) (Gate, error) {
	tree, err := verdict.Verify(s.dir, h.sha, "")
	switch {
	case errors.Is(err, verdict.ErrNoVerdict), errors.Is(err, verdict.ErrRejected):
		return Gate{Name: GateReview, Skill: SkillReview, Reason: fmt.Sprintf("tree %s: %v; simplify the diff, re-prove, then the verifier records a verdict", short(tree), err)}, nil
	case err != nil:
		return Gate{}, err
	}
	return Gate{Name: GateReview, OK: true, Reason: "tree " + short(tree) + " is accepted"}, nil
}

func (s *Stager) ship(ctx context.Context, h head) (Gate, error) {
	if h.pr == nil {
		return Gate{Name: GateShip, Skill: SkillShip, Reason: "no open pull request; the ship skill opens one"}, nil
	}
	results, err := gates.Evaluate(ctx, s.dir, s.client, *h.pr)
	if err != nil {
		return Gate{}, err
	}
	var missing []string
	ownerOnly := true
	for _, res := range results {
		if !res.OK {
			missing = append(missing, res.String())
			ownerOnly = ownerOnly && res.Gate == gates.OwnerApproval
		}
	}
	if len(missing) > 0 {
		return Gate{Name: GateShip, Skill: SkillShip, owner: ownerOnly, Reason: strings.Join(missing, "; ")}, nil
	}
	return Gate{Name: GateShip, OK: true, Reason: fmt.Sprintf("every merge gate holds for #%d at %s", h.pr.Number, short(h.sha))}, nil
}
