package gates

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/squitoey/atlas/internal/checkout"
	"github.com/squitoey/atlas/internal/claims"
	"github.com/squitoey/atlas/internal/migration"
	"github.com/squitoey/atlas/internal/notes"
	"github.com/squitoey/atlas/internal/proof"
	"github.com/squitoey/atlas/internal/repoconfig"
	"github.com/squitoey/atlas/internal/verdict"
)

const (
	Remote      = "origin"
	Prosecution = "migration-prosecution.md"
	Needed      = "NEEDED"
)

const (
	CI            = "ci"
	Proof         = "proof"
	Verdict       = "verdict"
	Claims        = "claims"
	Migration     = "migration"
	OwnerApproval = "owner-approval"
)

var Order = []string{CI, Proof, Verdict, Claims, Migration, OwnerApproval}

type PR struct {
	Number        int
	URL           string
	State         string
	Author        string
	Body          string
	HeadRef       string
	HeadSHA       string
	BaseRef       string
	BaseSHA       string
	DefaultBranch string
}

type Check struct {
	Name  string
	State string
}

type Review struct {
	Login    string
	State    string
	CommitID string
}

type Client interface {
	PullRequest(ctx context.Context, ref string) (PR, error)
	Checks(ctx context.Context, sha string) ([]Check, error)
	Reviews(ctx context.Context, number int) ([]Review, error)
	Viewer(ctx context.Context) (string, error)
	Merge(ctx context.Context, number int, method, sha string) error
}

type Result struct {
	Gate   string
	OK     bool
	Reason string
}

func (r Result) String() string {
	word := "missing"
	if r.OK {
		word = "ok"
	}
	return word + " " + r.Gate + ": " + r.Reason
}

func ok(gate, format string, args ...any) Result {
	return Result{Gate: gate, OK: true, Reason: fmt.Sprintf(format, args...)}
}

func missing(gate, format string, args ...any) Result {
	return Result{Gate: gate, Reason: fmt.Sprintf(format, args...)}
}

func Evaluate(ctx context.Context, repoDir string, client Client, pr PR) ([]Result, error) {
	results, _, err := evaluate(ctx, repoDir, client, pr)
	return results, err
}

type evaluation struct {
	ctx           context.Context
	repo          string
	client        Client
	pr            PR
	defaultRef    string
	policy        Policy
	owners        []string
	ownersFound   bool
	migrationsSet bool
	policyChanges []string
	head          *checkout.Tree
}

func evaluate(ctx context.Context, repoDir string, client Client, pr PR) (results []Result, policy Policy, err error) {
	if !strings.EqualFold(pr.State, "open") {
		return nil, Policy{}, fmt.Errorf("pull request #%d is %s, not open", pr.Number, strings.ToLower(pr.State))
	}
	if pr.DefaultBranch == "" || pr.BaseRef == "" || pr.HeadSHA == "" || pr.BaseSHA == "" {
		return nil, Policy{}, fmt.Errorf("pull request #%d is missing its default branch, base or head", pr.Number)
	}
	e := &evaluation{ctx: ctx, repo: repoDir, client: client, pr: pr, defaultRef: "refs/remotes/" + Remote + "/" + pr.DefaultBranch}
	if err := e.fetch(); err != nil {
		return nil, Policy{}, err
	}
	if err := e.readPolicy(); err != nil {
		return nil, Policy{}, err
	}
	if err := e.changedPolicy(); err != nil {
		return nil, Policy{}, err
	}
	if e.head, err = checkout.Detached(repoDir, pr.HeadSHA); err != nil {
		return nil, Policy{}, err
	}
	defer func() {
		if rmErr := e.head.Remove(); err == nil {
			err = rmErr
		}
	}()
	ci, err := e.ci()
	if err != nil {
		return nil, Policy{}, err
	}
	approval, err := e.approval()
	if err != nil {
		return nil, Policy{}, err
	}
	mig, touched := e.migration(approval.OK)
	approval = e.ownerApproval(approval, touched)
	return []Result{ci, e.proof(), e.verdict(), e.claims(), mig, approval}, e.policy, nil
}

func (e *evaluation) fetch() error {
	specs := []string{"+refs/heads/" + e.pr.DefaultBranch + ":" + e.defaultRef}
	if e.pr.BaseRef != e.pr.DefaultBranch {
		specs = append(specs, "+refs/heads/"+e.pr.BaseRef+":refs/remotes/"+Remote+"/"+e.pr.BaseRef)
	}
	if _, err := git(e.repo, append([]string{"fetch", "-q", Remote}, specs...)...); err != nil {
		return err
	}
	if _, err := git(e.repo, "fetch", "-q", Remote, "refs/pull/"+strconv.Itoa(e.pr.Number)+"/head"); err != nil {
		return err
	}
	fetched, err := git(e.repo, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return err
	}
	if fetched != e.pr.HeadSHA {
		return fmt.Errorf("pull request #%d moved from %s to %s while atlas merge read it; run it again", e.pr.Number, e.pr.HeadSHA, fetched)
	}
	if _, err := git(e.repo, "rev-parse", "--verify", e.pr.BaseSHA+"^{commit}"); err != nil {
		return fmt.Errorf("base %s of pull request #%d is not in this clone after fetching %s: %w", e.pr.BaseSHA, e.pr.Number, e.pr.BaseRef, err)
	}
	if err := notes.Fetch(e.repo, Remote, proof.Ref); err != nil {
		return err
	}
	return verdict.Fetch(e.repo, Remote)
}

func (e *evaluation) readPolicy() error {
	body, found, err := publishedFile(e.repo, e.defaultRef, MergeConfig)
	if err != nil {
		return err
	}
	if found {
		if e.policy, err = ParsePolicy(body); err != nil {
			return fmt.Errorf("on %s: %w", e.where(), err)
		}
	} else {
		e.policy = Policy{Method: "squash"}
	}
	body, e.ownersFound, err = publishedFile(e.repo, e.defaultRef, OwnersList)
	if err != nil {
		return err
	}
	e.owners = ParseOwners(body)
	_, e.migrationsSet, err = publishedFile(e.repo, e.defaultRef, migration.ConfigPath)
	return err
}

func (e *evaluation) where() string {
	return Remote + "/" + e.pr.DefaultBranch
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

var passing = []string{"success", "neutral", "skipped"}

func (e *evaluation) ci() (Result, error) {
	checks, err := e.client.Checks(e.ctx, e.pr.HeadSHA)
	if err != nil {
		return Result{}, err
	}
	if len(checks) == 0 {
		return missing(CI, "no check run or commit status on %s; CI has not reported on this head", short(e.pr.HeadSHA)), nil
	}
	var bad []string
	for _, c := range checks {
		if !slices.Contains(passing, strings.ToLower(c.State)) {
			bad = append(bad, c.Name+" is "+strings.ToLower(c.State))
		}
	}
	if len(bad) > 0 {
		return missing(CI, "%s on %s", strings.Join(bad, ", "), short(e.pr.HeadSHA)), nil
	}
	return ok(CI, "%d check(s) passed on %s", len(checks), short(e.pr.HeadSHA)), nil
}

func (e *evaluation) proof() Result {
	level, why := e.policy.Level(e.pr.BaseRef, e.pr.DefaultBranch)
	tree, err := proof.VerifyLevel(e.repo, e.pr.HeadSHA, level)
	if err != nil {
		return missing(Proof, "tree %s: %v (%s)", short(tree), err, why)
	}
	return ok(Proof, "tree %s passed at %s or higher (%s)", short(tree), level, why)
}

func (e *evaluation) verdict() Result {
	tree, err := verdict.Verify(e.repo, e.pr.HeadSHA, "")
	if err != nil {
		return missing(Verdict, "tree %s: %v", short(tree), err)
	}
	return ok(Verdict, "tree %s is accepted", short(tree))
}

func (e *evaluation) claims() Result {
	dir, err := repoconfig.EvidenceDir(e.head.Dir())
	if err != nil {
		return missing(Claims, "%v", err)
	}
	findings := claims.Check([]byte(e.pr.Body), claims.Options{Root: e.head.Dir(), EvidenceDir: dir})
	if len(findings) == 0 {
		return ok(Claims, "no claim of breadth in the pull request body lacks the cases checked")
	}
	var lines []string
	for _, f := range findings {
		lines = append(lines, fmt.Sprintf("body line %d: %q is not followed by the cases checked, each with evidence", f.Line, f.Phrase))
	}
	return missing(Claims, "%s", strings.Join(lines, "; "))
}

func (e *evaluation) migration(approved bool) (Result, bool) {
	_, err := os.Stat(filepath.Join(e.head.Dir(), migration.ConfigPath))
	atHead := err == nil
	if !atHead && !e.migrationsSet {
		return ok(Migration, "no %s on %s or at the head, so the gate is off", migration.ConfigPath, e.where()), false
	}
	if !atHead {
		return missing(Migration, "%s is on %s but the head removes it; the gate stays on", migration.ConfigPath, e.where()), true
	}
	g, err := migration.Open(e.head.Dir(), e.pr.BaseSHA)
	if err != nil {
		return missing(Migration, "atlas migration check failed: %v", err), true
	}
	if !g.Touched() {
		return ok(Migration, "no migration in this change"), false
	}
	if refusals := g.Refusals(g.Census()); len(refusals) > 0 {
		return missing(Migration, "atlas migration check refuses: %s", strings.Join(refusals, "; ")), true
	}
	if g.EvidenceDir == "" {
		return missing(Migration, "no %s names the folder that holds %s", repoconfig.EvidenceConfig, Prosecution), true
	}
	name := g.EvidenceDir + "/" + Prosecution
	body, err := os.ReadFile(filepath.Join(e.head.Dir(), filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) {
		return missing(Migration, "no %s at the head; run the migration prosecutor", name), true
	}
	if err != nil {
		return missing(Migration, "%v", err), true
	}
	if last := lastLine(string(body)); last != Needed {
		return missing(Migration, "%s ends with %q, not %s", name, last, Needed), true
	}
	if !approved {
		return missing(Migration, "the check passes and %s says %s, but no owner approved the head", name, Needed), true
	}
	return ok(Migration, "the check passes, %s says %s, and an owner approved the head", name, Needed), true
}

func lastLine(body string) string {
	lines := strings.Split(body, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
}

func (e *evaluation) approvalRequired(migrationTouched bool) []string {
	var why []string
	if migrationTouched {
		why = append(why, "the change has a migration")
	}
	if matches("feature/*", e.pr.HeadRef) && e.pr.BaseRef == e.pr.DefaultBranch {
		why = append(why, "a feature branch merges into the default branch")
	}
	if glob, found := e.policy.ApprovalGlob(e.pr.BaseRef); found {
		why = append(why, fmt.Sprintf("%s says approve %s", MergeConfig, glob))
	}
	if len(e.policyChanges) > 0 {
		why = append(why, "the change edits "+strings.Join(e.policyChanges, ", "))
	}
	return why
}

var policyFiles = []string{MergeConfig, OwnersList, migration.ConfigPath}

func (e *evaluation) changedPolicy() error {
	base, err := git(e.repo, "merge-base", e.pr.BaseSHA, e.pr.HeadSHA)
	if err != nil {
		return err
	}
	changed, err := git(e.repo, append([]string{"diff", "--name-only", "--no-renames", base, e.pr.HeadSHA, "--"}, policyFiles...)...)
	if err != nil {
		return err
	}
	e.policyChanges = strings.Fields(changed)
	return nil
}

func (e *evaluation) ownerApproval(approval Result, migrationTouched bool) Result {
	why := e.approvalRequired(migrationTouched)
	if len(why) == 0 {
		return ok(OwnerApproval, "not required for %s into %s", e.pr.HeadRef, e.pr.BaseRef)
	}
	approval.Reason += " (required: " + strings.Join(why, "; ") + ")"
	return approval
}

func (e *evaluation) approval() (Result, error) {
	if !e.ownersFound || len(e.owners) == 0 {
		return missing(OwnerApproval, "%s on %s lists no owner; only a listed owner's approval counts", OwnersList, e.where()), nil
	}
	reviews, err := e.client.Reviews(e.ctx, e.pr.Number)
	if err != nil {
		return Result{}, err
	}
	viewer, err := e.client.Viewer(e.ctx)
	if err != nil {
		return Result{}, err
	}
	latest := map[string]Review{}
	var seen []string
	for _, r := range reviews {
		login := strings.ToLower(r.Login)
		state := strings.ToUpper(r.State)
		if !slices.Contains(e.owners, login) || state == "COMMENTED" || state == "PENDING" {
			continue
		}
		latest[login] = r
	}
	for _, owner := range e.owners {
		r, found := latest[owner]
		switch {
		case !found:
		case owner == strings.ToLower(e.pr.Author):
			seen = append(seen, owner+" wrote the pull request, and an author's own approval never counts")
		case owner == strings.ToLower(viewer):
			seen = append(seen, owner+" is the account running atlas merge, and its approval never counts")
		case strings.ToUpper(r.State) != "APPROVED":
			seen = append(seen, owner+"'s latest review is "+strings.ToLower(r.State))
		case r.CommitID != e.pr.HeadSHA:
			seen = append(seen, owner+" approved "+short(r.CommitID)+", not the head")
		default:
			return ok(OwnerApproval, "%s approved %s", owner, short(e.pr.HeadSHA)), nil
		}
	}
	reason := fmt.Sprintf("no owner listed in %s on %s approved %s", OwnersList, e.where(), short(e.pr.HeadSHA))
	if len(seen) > 0 {
		reason += ": " + strings.Join(seen, "; ")
	}
	return missing(OwnerApproval, "%s", reason), nil
}
