---
name: ship
description: Carries a proven, accepted branch to a merged pull request. Checks the diff was simplified and reviewed, writes a PR body a cold reader can review, opens it ready for review, watches CI, fixes failures, resolves conflicts and review comments, then ends with `atlas merge`. Use when the proof is recorded and the verdict is accepted, when the user says "ship it" or "open the PR", or when the stage runner names Ship.
---

# Ship

The work is done and proven. This skill makes it easy to review and gets it merged. It does not
add features. Anything that changes what the code does goes back to Build.

Arguments: the work item id (for example `issue-42`) and the base branch. With no base, use the
repository's default branch.

## 1. Check the preconditions

Run each check in order. On the first that fails, stop and name the stage to go back to.

| Check | Command | If it fails, go back to |
|---|---|---|
| Clean, committed tree | `git status --porcelain` prints nothing | Build: commit or drop the changes |
| Lint clean | `atlas lint` | Build |
| Proof at the level the base needs | `atlas proof verify --level full HEAD` (`deep` for a feature branch into the default branch) | Prove |
| Red proof, for a bug fix | `atlas proof verify --red HEAD` | Red test |
| Verdict accepted at this tree | `atlas verdict verify --item <id> HEAD` | Simplify, then Review |

Fetch the notes first (`atlas proof fetch origin`, `atlas verdict fetch origin`), so a proof or
verdict recorded in another clone counts.

## 2. Check the diff was simplified

The flow is Build, Prove, Simplify, Review, Ship. The runner simplifies the diff before Review,
so one review covers the diff that ships. Ship does not simplify; it checks that it happened.

No accepted verdict at the head tree means the diff changed after Review. Go back to Simplify,
then Review. If you find a diff that breaks any rule below, go back to Simplify too; do not fix
it here.

What Simplify must already have done:

1. **Cleaned up the diff.** The `deslop` skill stripped AI junk, and the host's simplify or
   code-review cleanup ran if it has one. Then:
   - minimize reader load: one-caller wrappers collapsed, layers cut, mutable scope shrunk
   - subtract before you add: whatever the change no longer needs is deleted
2. **One idea per PR.** A diff with more than one idea a reviewer can hold at once was split on
   real seams: a migration alone, read before write, replacement before removal, independent
   pieces. Each split is its own stacked PR with its own proof.
3. **Commits read as a story.** Each commit builds and passes on its own.

Every change Simplify made was re-proven with `atlas proof` before Review.

## 3. Write the PR body

Write it for a reader who was not in the session and cannot ask what you meant. Use these
sections, in this order. Keep it short; no section repeats another.

1. **What and why**: two to four sentences, plain words. End with `Closes #n` only when the PR
   finishes the issue, else `Refs #n`. Check the number is the issue you mean.
2. **How to read it**: the files in the order a reviewer should read them, one line each on what
   to look at.
3. **Evidence**: the proof levels recorded at the head (`atlas proof verify --level …`), the
   verdict, and the real-app evidence inline: screenshots and images embedded, API bodies in
   collapsible `<details>` blocks. Link each to its file under the evidence folder (named in
   `.atlas/evidence`). For a bug, the red test.
4. **Cases checked**: for every claim of breadth ("works for every…", "all … types"), the list
   of cases checked, each with an evidence link.
5. **Risk and rollback**: what could break, and how to undo it.
6. **Not in this PR**: what was left out on purpose.

Write the body to a file outside the repository, then check it:

```sh
atlas claims <body-file>
atlas terms message <body-file>   # when the repository keeps a private-terms list
```

Fix every finding before opening. Open the PR ready for review, never as a draft.

## 4. Watch the PR

Prefer the host's PR tools when they exist: a tool that watches a PR, reads CI logs and reruns a
job. They tell you when something changes. Do not write a polling loop or sleep.

Without them, check once per state change, not on a timer:

```sh
gh pr checks <pr>
gh run view <run-id> --log-failed
```

Gate on the command's exit code. Do not pipe it into another command that hides a failure.

## 5. CI failure

1. Read the failing log. Quote the line that shows the cause.
2. Reproduce it locally. A failure you cannot reproduce is not fixed yet.
3. Fix it, commit, re-prove with `atlas proof` at the level the base needs, and push.
4. A changed tree has no verdict. If the fix changes behavior, it goes back through Review.

A flaky test is not rerun blindly. Say why it is flaky, with evidence, or fix it. A rerun is
allowed only after you have named the cause and it is outside this change.

## 6. Conflicts

1. Rebase onto the base. Never create a merge commit.
2. Resolve each conflict, then re-prove. A rebase that leaves the tree unchanged keeps its proof
   and its verdict; check with `atlas proof verify` before rerunning anything.
3. Push. Where the repository's hooks refuse a force push, push to a new branch, open a new PR,
   close the old one, and link each to the other.

## 7. Review comments

1. List every comment as an action: fix, or answer.
2. Fix it, or answer with a reason a reader can check.
3. Resolve each thread once it is fixed or answered.
4. A requested change that alters behavior goes back through Build (the `tdd` skill) and Review.
   Then re-prove and come back here.

## 8. Stop cases

Ask the owner, and keep working anything that does not depend on the answer:

- A reviewer asks for something that changes the scope or a domain rule.
- Two fixes for the same CI failure have failed. Do not try a third. Question the premise: is the
  test right, is the cause what you think, does the change belong here?

## 9. Merge

Run `atlas merge <pr>` once CI is green, every thread is resolved, and there are no conflicts.

If it refuses, it names the gate that failed. Go back to that gate, do what it asks, and run
`atlas merge` again. Never merge any other way: not the host's merge button, API or CLI, and
never by hand.

## Rules

- Never weaken, skip or delete a test to turn CI green.
- Never push with hooks turned off.
- Every push is re-proven first. A pushed tree with no proof cannot merge.
- Keep the PR to one idea. A new idea found here becomes a new issue.
