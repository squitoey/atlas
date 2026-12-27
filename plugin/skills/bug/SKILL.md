---
name: bug
description: Turns the owner's bug report into an issue and a test that failed before the fix, then hands it to the stage runner. Files or adopts the issue, reproduces the bug, writes the red test and records it with `atlas proof red`, and runs the runner on the issue. Use when the user runs /bug, says something is broken, pastes an error or a log, or describes behavior that differs from what they expected.
---

# Bug

A bug is fixed when a test that failed before the fix passes after it, and the fix is merged.
This skill gets the start right: one issue, a reproduction, and the red test. The runner
(`/atlas:atlas`) carries it from there to the merge.

Never claim a cause without a red test or captured evidence that shows it. "Probably" is not a
cause. Say what you saw and what you have not yet shown.

Arguments: what happened, what was expected, and where. An issue reference (`#n`,
`owner/repo#n` or its URL) adopts that issue instead of filing a new one.

## 1. Read the report

Write down one line each:

- **What happened**: the behavior, with the exact error text or output.
- **Expected**: what should have happened instead.
- **Where**: the screen, command, endpoint or job, and the environment.

When the owner pasted logs or an error without naming the environment they came from, ask which
one, and wait for the answer. The same message means different things in production and on a
laptop. Find everything else yourself (the version, the code path, recent changes); ask only
what only the owner knows.

## 2. File or adopt the issue

1. With an issue reference, read it with every comment: `gh issue view <n> --comments`.
2. Without one, search the open issues for the same symptom: `gh issue list --search "<error text>"`.
   Adopt a match instead of filing a duplicate.
3. Otherwise file one. The title states the symptom, not a guessed cause. The body holds the three
   lines from step 1 and, on its own line, the marker `<!-- atlas:bug -->`. Add the `bug` label.
4. Check it: `atlas stage #n` prints `bug` and the gate `red`.

## 3. Reproduce

Reproduce the bug before you change any code, with the inputs and the kind of environment from
the report. Use the repository's verification skill to drive the real app when one exists.

Capture what you see: the command and its output, a screenshot, a log line, a response body. Save
it under the evidence folder that `.atlas/evidence` names, so the pull request can link it.

If the reported steps and their obvious variations do not reproduce it, stop: post one
`atlas:question` comment on the issue (see "Stop cases") that lists what you tried, what you saw,
and what you need from the owner. Do not write a fix for a bug you have not seen.

## 4. Write the red test

1. Create a worktree on a branch named `atlas/<n>-<short-name>`, from the branch the fix merges
   into: the default branch, or `feature/<m>` when the bug belongs to a feature in flight.
2. Write the smallest test that fails for the reason the bug happens, using the `tdd` skill. Test
   the behavior the owner sees, not an internal detail.
3. Run it and watch it fail. Quote the failure line. A test that fails for another reason (a
   typo, a missing fixture) proves nothing; fix the test until it fails for the bug.
4. Write the fix, red to green, with the `tdd` skill. Commit the test and the fix.
5. Record the red proof on the committed tree:

   ```sh
   atlas proof red --base "$(git merge-base HEAD origin/<base>)" <test files>
   atlas proof
   ```

   `atlas proof red` runs the fast tests on the commit before the fix with only these test files
   from HEAD, and records the proof only if they fail there. The proof is keyed to the tree, and
   a push runs the tests, so the red proof is recorded on the tree with the fix. Every new commit
   needs it recorded again; the runner does that when `atlas stage` names the `red` gate.
6. Push the branch. The pre-push hook records and pushes the proof notes.

## 5. Hand to the runner

Run `/atlas:atlas #n`. From here `atlas stage` names each gate and the skill that clears it:
build, prove, review, ship, then `atlas merge`.

## Stop cases

These are the only times to ask the owner. Each is one `atlas:question` comment on the issue: its
first line is `atlas:question`, then the question, what you already know, your recommendation, and
what you will do once it is answered. Everything else runs and shows its proof instead of asking.

1. The fix rests on a domain rule that the repository's glossary and decision records do not state.
2. The bug cannot be reproduced.
3. The step is irreversible or outside the repository: production, the owner's local setup, a
   payment provider.
4. The fix needs a migration.
5. The change was rejected twice.

## Rules

- One bug, one issue, one branch. A second bug found on the way gets its own issue.
- Never weaken, skip or delete a test to make the red test pass, and never turn hooks off.
- The red test stays in the change. It is the evidence that the bug existed and is gone.
