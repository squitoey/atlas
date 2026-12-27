package stage_test

import (
	"strings"
	"testing"

	"github.com/squitoey/atlas/internal/gates"
	"github.com/squitoey/atlas/internal/proof"
	"github.com/squitoey/atlas/internal/stage"
	"github.com/squitoey/atlas/internal/verdict"
)

func TestABugMovesThroughEachGateAsItsEvidenceIsRecorded(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.want(issue7, stage.Ready, stage.GateRed, stage.SkillTDD, "no open pull request that closes o/r#7 and no branch atlas/7-*")
	w.fix()
	w.want(issue7, stage.Ready, stage.GateRed, stage.SkillTDD, "has no red proof")
	w.red()
	w.want(issue7, stage.Ready, stage.GateBuild, stage.SkillTDD, "has no fast proof")
	w.prove(proof.Fast)
	w.want(issue7, stage.Ready, stage.GateProve, stage.SkillVerify, "has no full proof")
	w.prove(proof.Full)
	w.want(issue7, stage.Ready, stage.GateReview, stage.SkillReview, "no verdict for this tree")
	w.verdict(verdict.Accepted)
	w.want(issue7, stage.Ready, stage.GateShip, stage.SkillShip, "no open pull request")
	w.openPR(branch)
	w.want(issue7, stage.Ready, stage.GateProve, stage.SkillVerify, "has no deep proof (the default branch needs deep)")
	w.prove(proof.Deep)
	r := w.want(issue7, stage.Ready, stage.GateMerge, stage.SkillMerge, "every gate holds at "+w.head[:12])
	if r.Head != w.head || r.PR != prNumber {
		t.Fatalf("head %q pr %d, want %q and %d", r.Head, r.PR, w.head, prNumber)
	}
	names := make([]string, 0, len(r.Gates))
	for _, g := range r.Gates {
		names = append(names, g.Name)
	}
	if got := strings.Join(names, " "); got != "red build prove review ship merge" {
		t.Fatalf("gates %q", got)
	}
	if worktrees := strings.Count(git(t, w.eval, "worktree", "list", "--porcelain"), "worktree "); worktrees != 1 {
		t.Fatalf("%d worktrees left in the clone, want 1", worktrees)
	}
}

func TestABugIsNamedByItsLabelOrTheTemplateMarkerAndEverythingElseIsAFeature(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	marked := stage.Ref{Repo: repo, Number: 8}
	plain := stage.Ref{Repo: repo, Number: 10}
	labelled := stage.Ref{Repo: repo, Number: 11}
	w.addIssue(marked, "Marked", "What happened\n"+stage.BugMarker+"\n")
	w.addIssue(plain, "Plain", "An idea", "enhancement")
	w.addIssue(labelled, "Labelled", "", "Bug")
	for ref, want := range map[stage.Ref]string{marked: stage.Bug, plain: stage.Feature, labelled: stage.Bug} {
		if got := w.stage(ref).Kind; got != want {
			t.Errorf("%s: kind %q, want %q", ref, got, want)
		}
	}
}

func feature(w *world) {
	w.addIssue(issue7, "Add the thing", "An idea")
}

func TestAFeatureWithoutASpecGoesToTheFeatureSkill(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	feature(w)
	w.want(issue7, stage.Ready, stage.GateSpec, stage.SkillFeature, "no atlas:spec comment by agent")
}

func TestAPostedSpecWaitsForTheOwner(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	feature(w)
	w.comment(issue7, agent, stage.SpecMarker+"\nScope: one slice.")
	w.want(issue7, stage.WaitingOwner, stage.GateSpec, stage.SkillFeature, "waits for an owner's comment with the line approved")
}

func TestASpecApprovedByANonOwnerDoesNotCount(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	feature(w)
	w.comment(issue7, agent, stage.SpecMarker+"\nScope.")
	w.comment(issue7, stranger, "approved")
	w.want(issue7, stage.WaitingOwner, stage.GateSpec, stage.SkillFeature, "waits for an owner")
}

func TestTheAgentCannotApproveItsOwnSpecEvenWhenListedAsAnOwner(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	feature(w)
	w.comment(issue7, agent, stage.SpecMarker+"\nScope.")
	w.comment(issue7, agent, "approved")
	w.want(issue7, stage.WaitingOwner, stage.GateSpec, stage.SkillFeature, "waits for an owner")
}

func TestApprovalNeedsALineThatIsExactlyApproved(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	feature(w)
	w.comment(issue7, agent, stage.SpecMarker+"\nScope.")
	w.comment(issue7, owner, "not approved yet")
	w.want(issue7, stage.WaitingOwner, stage.GateSpec, stage.SkillFeature, "waits for an owner")
}

func TestAnApprovalBeforeTheLatestSpecDoesNotCount(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	feature(w)
	w.comment(issue7, agent, stage.SpecMarker+"\nFirst scope.")
	w.comment(issue7, owner, "approved")
	w.comment(issue7, agent, stage.SpecMarker+"\nSecond scope.")
	w.want(issue7, stage.WaitingOwner, stage.GateSpec, stage.SkillFeature, "/c3 waits for an owner")
}

func TestAnOwnerApprovalMovesTheFeatureToBuild(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	feature(w)
	w.comment(issue7, agent, stage.SpecMarker+"\nScope.")
	w.comment(issue7, owner, "Looks right.\napproved\n")
	r := w.want(issue7, stage.Ready, stage.GateBuild, stage.SkillTDD, "no open pull request")
	if !r.Gates[0].OK || r.Gates[0].Name != stage.GateSpec || !strings.Contains(r.Gates[0].Reason, "approved by owner") {
		t.Fatalf("first gate %+v", r.Gates[0])
	}
}

func TestAFeatureNeedsNoRedProof(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	feature(w)
	w.comment(issue7, agent, stage.SpecMarker+"\nScope.")
	w.comment(issue7, owner, "approved")
	w.fix()
	w.prove(proof.Fast)
	w.want(issue7, stage.Ready, stage.GateProve, stage.SkillVerify, "has no full proof")
}

func TestALintFindingAtTheHeadHoldsBuild(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.push(map[string]string{"test.sh": "#!/bin/sh\ntest -f fixed\n", "fixed": "x\n", "x.go": "package x\n\n// note\nvar X = 1\n"})
	w.red()
	w.prove(proof.Fast)
	w.want(issue7, stage.Ready, stage.GateBuild, stage.SkillTDD, "atlas lint at "+w.head[:12]+": x.go:3 no-comments")
}

func TestAnOpenQuestionBlocksTheNodeUntilAnOwnerAnswers(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.comment(issue7, agent, stage.QuestionMarker+": which environment do the logs come from?")
	r := w.want(issue7, stage.Blocked, stage.GateRed, stage.SkillTDD, "")
	if len(r.Stops) != 1 || r.Stops[0].Kind != "question" || r.Stops[0].Text != "which environment do the logs come from?" || r.Stops[0].URL == "" {
		t.Fatalf("stops %+v", r.Stops)
	}
	w.comment(issue7, stranger, "I think production")
	w.comment(issue7, agent, "Still waiting on the owner.")
	w.want(issue7, stage.Blocked, stage.GateRed, stage.SkillTDD, "")
	w.comment(issue7, owner, "Local.")
	if r := w.want(issue7, stage.Ready, stage.GateRed, stage.SkillTDD, ""); len(r.Stops) != 0 {
		t.Fatalf("stops %+v after the owner answered", r.Stops)
	}
}

func TestACommentThatOnlyMentionsTheMarkerIsNotAQuestion(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.comment(issue7, agent, "The runner posts "+stage.QuestionMarker+" comments.")
	w.want(issue7, stage.Ready, stage.GateRed, stage.SkillTDD, "")
}

func rejectTwice(w *world) {
	w.fix()
	w.red()
	w.prove(proof.Full)
	w.verdict(verdict.Rejected)
	w.push(map[string]string{"fixed": "y\n"})
	w.red()
	w.prove(proof.Full)
	w.verdict(verdict.Rejected)
}

func TestTwoRejectionsStopTheNodeToAttackThePremise(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	rejectTwice(w)
	r := w.want(issue7, stage.Blocked, stage.GateReview, stage.SkillReview, "rejected")
	if len(r.Stops) != 1 || r.Stops[0].Kind != "rejections" || !strings.Contains(r.Stops[0].Text, "issue-7 was rejected on 2 trees; attack the premise") {
		t.Fatalf("stops %+v", r.Stops)
	}
}

func TestAnAnsweredQuestionLiftsTheRejectionStop(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	rejectTwice(w)
	w.comment(issue7, agent, stage.QuestionMarker+"\nTwo rejections: is the premise right?")
	w.comment(issue7, owner, "Yes; split it.")
	w.want(issue7, stage.Ready, stage.GateReview, stage.SkillReview, "rejected")
}

func TestOneRejectionDoesNotStopTheNode(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.fix()
	w.red()
	w.prove(proof.Full)
	w.verdict(verdict.Rejected)
	w.want(issue7, stage.Ready, stage.GateReview, stage.SkillReview, "rejected")
}

func shipReady(w *world, headRef string) {
	w.fix()
	w.red()
	w.prove(proof.Deep)
	w.verdict(verdict.Accepted)
	w.openPR(headRef)
}

func TestShipReusesTheMergeGates(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shipReady(w, branch)
	w.client.checks = []gates.Check{{Name: "build", State: "failure"}}
	w.want(issue7, stage.Ready, stage.GateShip, stage.SkillShip, "missing ci: build is failure")
}

func TestAShipThatLacksOnlyTheOwnersApprovalWaitsForTheOwner(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shipReady(w, "feature/7")
	w.want(issue7, stage.WaitingOwner, stage.GateShip, stage.SkillShip, "missing owner-approval")
}

func TestAPullRequestIsLinkedByAClosingKeywordWhenTheHostListsNoClosingReference(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shipReady(w, branch)
	w.client.branches = nil
	w.client.prs[issue7][0].Closes = nil
	if r := w.stage(issue7); r.PR != prNumber {
		t.Fatalf("pr %d, want %d", r.PR, prNumber)
	}
}

func TestAPullRequestThatOnlyMentionsTheIssueIsNotItsHead(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shipReady(w, branch)
	w.client.branches = nil
	w.client.prs[issue7][0].Closes = nil
	w.client.prs[issue7][0].Body = "Refs #7 and closes #70.\n"
	w.want(issue7, stage.Ready, stage.GateRed, stage.SkillTDD, "no open pull request")
}

func TestAClosedIssueOrAMergedPullRequestIsDone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.client.prs[issue7] = []stage.PullRequest{{Number: prNumber, State: "merged", Closes: []stage.Ref{issue7}}}
	w.want(issue7, stage.Done, "", "", "pull request #9 merged")
	w.close(issue7)
	w.want(issue7, stage.Done, "", "", "the issue is closed")
}

func TestTwoBranchesForOneIssueAreRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.client.branches[repo] = []stage.Branch{{Name: "atlas/7-a", SHA: "1"}, {Name: "atlas/7-b", SHA: "2"}, {Name: "atlas/70-c", SHA: "3"}}
	_, err := w.stager().Stage(t.Context(), issue7)
	if err == nil || !strings.Contains(err.Error(), "o/r#7 has 2 branches (atlas/7-a, atlas/7-b)") {
		t.Fatalf("err %v", err)
	}
}

func TestAnIssueInAnotherRepositoryNamesTheCloneItsHeadGatesNeed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	other := stage.Ref{Repo: "x/y", Number: 4}
	w.addIssue(other, "Elsewhere", "", "bug")
	w.want(other, stage.Ready, stage.GateClone, "", "run atlas stage x/y#4 in a clone of x/y")
}
