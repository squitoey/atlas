---
name: atlas
description: The stage runner. With an issue, works its whole tree (sub-issues and dependencies, in any repository) until every node is closed, reading each node's next gate from `atlas stage` and running the skill that clears it. With no issue, lists every open question waiting on the owner and every tree in flight. A stop case becomes one `atlas:question` comment on its node, and the run keeps going on everything that does not depend on it. Use when the user runs /atlas, says "keep going", "resume #n", or asks what is in flight or waiting on them.
---

# Atlas

The runner turns "build this" into merged pull requests without a queue of labels. Where each
item stands is read from evidence: comments, proof notes, verdicts and the merge gates. The run
does not stop while a node it can work on remains, and it never leaves a node without a reason the
owner can answer.

Arguments: an issue reference (`#n`, `owner/repo#n` or its URL), or nothing.

## With no argument: what is waiting

1. `atlas stage` lists every open `atlas:question` in the repositories `.atlas/repos` names,
   oldest first. Each line names its issue and links the question.
2. List the trees in flight: open `feature/*` branches (`git ls-remote origin 'refs/heads/feature/*'`)
   and open pull requests by the agent account (`gh pr list --author @me`). For each feature root,
   run `atlas stage #n --tree`.
3. Print one list: the questions first, oldest first, then each tree with its ready, blocked and
   waiting-owner nodes. Do no work in this mode.

## With an issue: the loop

Work in a clone of the issue's repository.

1. **Read the tree.** `atlas stage #n --tree --json`. It lists every node dependencies first:
   `done`, `ready` (with its next gate and skill), `blocked` (with the dependency or question
   that holds it) or `waiting-owner`.
2. **Pick the ready nodes.** Take them in the order the tree gives. Nodes that do not depend on
   each other run in parallel, each in its own worktree and its own agent, within the host's
   agent limit and never more than three at once. A node whose gate is `clone` lives in another
   repository: work it from a clone of that repository.
3. **Run the gate's skill** on each node:

   | Gate | Do |
   |---|---|
   | `spec` | The `feature` skill: plan, spec, wait for approval. A vague node goes here too, never to a parked label. |
   | `red` | The `tdd` skill: the test that fails for the bug, then `atlas proof red --base <merge-base> <tests>` on the committed tree. |
   | `build` | The `tdd` skill: red to green, `atlas lint` clean, `atlas proof`. A feature root with an approved multi-slice spec and no sub-issues goes back to the `feature` skill's design and slicing steps first. |
   | `prove` | The repository's verification skill: drive the real app, save the evidence under the evidence folder, run `atlas proof --level <level>` at the level the gate names, and back each claim in the pull request body with its cases. |
   | `review` | Simplify first: the `deslop` skill or `/simplify` on the diff, one idea per pull request (split on real seams into stacked pull requests, each with its own proof), commits ordered as a story. Re-prove after any change. Then the `verifier` agent, cold, with the item `issue-<n>`, the base and the pull request body file. The verifier rejects a diff that was not simplified. |
   | `ship` | The `ship` skill. Its Evidence section is the output of `atlas stage --pr-evidence <pr>`, pasted, never written by hand. |
   | `merge` | `atlas merge <pr>`. |
   | `clone` | Switch to a clone of the node's repository and read the node there. |

4. **Commit the evidence.** Commit what the skill produced, push (the pre-push hook records and
   pushes the proof notes), and push verdicts with `atlas verdict push origin`.
5. **Read the tree again** and go back to step 2.

## Branches

- A slice of feature `#n` branches from `feature/<n>` as `atlas/<m>-<short-name>`, and its pull
  request targets `feature/<n>`. `atlas merge` merges it once its gates hold.
- When every slice is closed, the feature root's head is `feature/<n>`, and its pull request into
  the default branch needs `deep` proof, the `verifier` on the whole branch
  (`git diff <default>...feature/<n>`), and the owner's acceptance: an approving review on the
  head after they follow the spec's acceptance steps. `atlas merge` refuses it without all three.
- A work item with no feature branch goes straight to the default branch as
  `atlas/<n>-<short-name>`.

## Stop cases

These are the only times to ask the owner:

1. The change rests on a domain rule that the repository's glossary and decision records do not
   state.
2. A bug cannot be reproduced. A cause is never claimed without a red test or captured evidence.
3. A step is irreversible or outside the repository: production, the owner's local setup, a
   payment provider.
4. A migration.
5. Two rejections on the same item. Use the `principle-attack-the-premise` skill before asking:
   the next question is about the premise, not a third fix.

On a stop case, post one comment on that node, and only one:

```text
atlas:question
<the question, in one or two sentences>

What I know: <what you found, with links to the evidence>
I recommend: <your answer, and why>
Once answered: <what the runner will do next on this node>
```

Then keep going. The node shows as `blocked` until an owner comments after the question, and
every node that does not depend on it carries on. Never set a node aside without a question
attached.

## When the run ends

The run ends only when every node is `done`, or when only `blocked` and `waiting-owner` nodes
remain. Then print one list, and post it as one comment on the root issue: every open question,
oldest first, each with its node, a link to the question, and what happens once it is answered;
then each `waiting-owner` node and what the owner is asked to do (approve a spec, accept a
feature).

On resume, `/atlas:atlas #n` reads the tree again: answered questions unblock their nodes and the
loop carries on.

## Rules

- Merge only with `atlas merge`. Never the host's merge button, API or CLI.
- Never push with hooks turned off, and never weaken, skip or delete a test to clear a gate.
- Do not poll. Re-read the tree after each step finishes, and wait on the host's tools for CI.
- One node, one worktree, one branch. Remove a worktree once its node is merged.
