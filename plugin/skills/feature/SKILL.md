---
name: feature
description: Takes an idea or an issue from a plan to slices the stage runner can build. Grills the owner, checks every domain term against the glossary and decision records, attacks the premise, posts the spec as an `atlas:spec` comment and waits for the owner's `approved`; then designs the types, slices the work into sub-issues with `Depends on` lines, opens `feature/<n>` and hands the tree to the runner. Use when the user runs /feature, describes something new to build, or the runner finds a node too vague to build.
---

# Feature

A feature starts as an idea and ends as a tree of small issues, each one a pull request a
reviewer can hold in their head. This skill does the thinking before code exists: what to
build, what not to build, and in what order. The runner (`/atlas:atlas`) builds it.

Arguments: the idea in the owner's words, or an issue reference (`#n`, `owner/repo#n` or its
URL). The runner calls this skill on a vague node with that node's reference.

## 1. File or adopt the issue

- With a reference, read the issue with every comment: `gh issue view <n> --comments`.
- Without one, search open issues for the same idea and adopt a match. Otherwise file one whose
  title names the outcome and whose body is the idea in the owner's words. No `bug` label.

## 2. Plan

Read before you ask. Load the glossary (the file `.atlas/glossary` names, else the repository's
`CONTEXT.md`), the decision records, and the code the idea touches on the default branch.

1. **Grill the owner** with the `grilling` skill: one question at a time, each with your
   recommended answer, walking the decisions in the order they depend on each other. Do not ask
   what the code or the docs already answer; read it.
2. **Check your understanding of every domain term** the idea uses. For each one, find where the
   glossary or a decision record defines it, and quote it. A term with no written definition, or
   one the owner uses differently from the written one, is a stop case: ask, and record the answer
   where the repository keeps its glossary and decisions once the owner confirms it.
3. **Attack the premise.** Is this the problem, or a symptom of another one? Does something that
   exists already do most of it? What is the smallest change that gets the outcome? What would
   make it harder later? Say what you found, even when it argues against building it.

Ask only what the spec cannot settle without the owner. When the runner sent you here for a
vague node, draft the spec first and ask only those questions.

## 3. Write the spec

Post the spec as one issue comment whose first line is exactly `atlas:spec`:

```sh
gh issue comment <n> --body-file <spec-file>
```

Write the file outside the repository. Sections, in order:

- **Outcome**: what the owner can do afterwards that they cannot do now.
- **Scope**: what is in, and what is explicitly out.
- **Terms**: each domain term the change rests on, with where it is defined.
- **Slices**: one line each: what it changes, the seam it splits on, what it depends on, and the
  proof level it needs. Split on real seams: a migration alone, read before write, a replacement
  before the removal of what it replaces, independent endpoints. Never split code from its tests.
- **Acceptance steps**: numbered steps the owner can follow in the running app to accept the
  whole feature, each with what they should see.
- **Risks**: what could break, who it affects, and how to roll back.
- **Migrations**: every schema or data migration, each flagged as its own slice. A migration is a
  stop case and waits for the owner.
- **Open questions**: only those the spec cannot settle, each with your recommendation.

Check the file with `atlas claims <spec-file>`, and `atlas terms message <spec-file>` when the
repository keeps a private-terms list.

A revised spec is a new `atlas:spec` comment. Only the latest counts, and it needs a new approval.

## 4. Wait for approval

The spec is approved when an owner (a login in `.atlas/owners` on the default branch) comments
after it with a line that is exactly `approved`. `atlas stage #n` says `waiting-owner` until then.

Do not design or build before it. Tell the owner the spec is posted and what to answer, then end
this skill; the runner keeps working everything else.

## 5. Design

After approval, sketch the types, signatures and module boundaries before any code, with the
`architect` skill. Put the design where the first slice that needs it can read it: in that
slice's issue body.

Use the `arena` skill only when the design is still open after that: two shapes that both fit the
spec and differ in what they make easy later. A design the spec already settles needs no arena.

## 6. Slice

A feature with one slice needs no sub-issues: its branch is `atlas/<n>-<short-name>` into the
default branch. Go to step 8.

Otherwise:

1. File one issue per slice, in the repository that owns the change. The body holds what it
   changes, its acceptance check, and one `Depends on #m` (or `Depends on owner/repo#m`) line per
   slice it waits for. A slice that touches a migration says so in its title.
2. Make each one a sub-issue of the feature:

   ```sh
   id=$(gh api repos/<owner>/<repo>/issues/<m> --jq .id)
   gh api repos/<owner>/<repo>/issues/<n>/sub_issues -F sub_issue_id="$id"
   ```

3. Check the order: `atlas stage #n --tree` lists the slices dependencies first and refuses a
   cycle. Fix the `Depends on` lines until it prints the order the spec intends.

## 7. Open the feature branch

Create `feature/<n>` from the head of the default branch and push it. Each slice branches from
it as `atlas/<m>-<short-name>`, and its pull request targets `feature/<n>`.

## 8. Hand to the runner

Run `/atlas:atlas #n`.

## Stop cases

These are the only times to ask the owner. Each is one `atlas:question` comment on the issue it
blocks: its first line is `atlas:question`, then the question, what you already know, your
recommendation, and what will happen once it is answered.

1. The change rests on a domain rule that the glossary and decision records do not state.
2. A bug cannot be reproduced.
3. A step is irreversible or outside the repository: production, the owner's local setup, a
   payment provider.
4. A migration.
5. Two rejections on the same item.

## Rules

- No code before the spec is approved.
- The spec is the contract. A change of scope found later is a new `atlas:spec` comment and a new
  approval, not a quiet edit.
- Each slice is one idea, one pull request, and independently proven.
