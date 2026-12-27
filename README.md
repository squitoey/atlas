# atlas

atlas is a set of tools for AI-assisted development: a CLI, lint rules, agent hooks, skills
and agents that any repository can pull in.

## Install

```sh
go install github.com/squitoey/atlas/cmd/atlas@latest
```

Or download a binary for macOS or Linux, amd64 or arm64, from the
[releases](https://github.com/squitoey/atlas/releases), and check it against `checksums.txt`.
A `v*` tag builds and publishes a release. `atlas version` prints the version.

## Keep private terms out of a public repository

`atlas terms` refuses text that contains any term from your private list: company names,
hosts, emails, or anything else that must never be published. Reports name the line and the
term's number, never the term itself, so CI logs stay clean.

The list has one term per line, and matching ignores case. atlas reads it from the
`ATLAS_PRIVATE_TERMS` environment variable, or from `~/.config/atlas/private-terms`. With no
list, every check fails.

```sh
atlas terms staged          # files staged for commit, and their paths
atlas terms message <file>  # a commit message
atlas terms history         # every commit message and added line, on every ref
```

## Keep code and docs from drifting

`atlas lint` checks every tracked or new file in the repository, skipping `testdata/` and
`node_modules/`:

- `no-comments` refuses comments in Go, TypeScript, JavaScript and Java. Allowed: tool
  directives (`//go:`, `//nolint`, `eslint-disable*`, `eslint-enable`, `@ts-expect-error`,
  `prettier-ignore`, `biome-ignore`, `/// <reference`, `//# sourceMappingURL=`,
  `//noinspection`, `CHECKSTYLE`, `NOSONAR`), license headers and generated-file headers at
  the top of the file, and `/** @deprecated <reason> */`. `@ts-ignore` is refused; use
  `@ts-expect-error`. Slashes inside strings, template literals, regexes, char literals and
  Java text blocks are not comments.
- `markdown-allowlist` refuses markdown other than `README.md`, `AGENTS.md`, a `CLAUDE.md`
  symlink, `SKILL.md` and agent files under `plugin/`, and the places Claude Code and Codex
  read skills, agents and commands from: any markdown inside a `.claude/skills/<skill>/`
  folder at any depth, `.claude/agents/*.md`, `.claude/commands/*.md`, and markdown directly
  in a `.agents/skills/<skill>/` folder. A repository can allow more with globs, one per
  line, in `.atlas/markdown-allowlist`. `*` matches within one folder; a `**` segment matches
  zero or more folders, so `docs/**/*.md` covers `docs/a.md` and `docs/x/y/a.md`. A
  `CLAUDE.md` line allows a root `CLAUDE.md` that is a regular file rather than a symlink.
- `strict-typescript` refuses a `tsconfig*.json` that neither extends a path ending in
  `tsconfig.strict.json` (directly or through local `extends`) nor sets `strict`,
  `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `noImplicitOverride`,
  `noPropertyAccessFromIndexSignature`, `noFallthroughCasesInSwitch` and
  `useUnknownInCatchVariables`. As a backstop it refuses `as any`, `<any>`, `: any` and the
  non-null assertions `x!.` and `x!)` in `.ts` and `.tsx` files outside fixture folders.
  atlas ships the base config in `configs/tsconfig.strict.json` and an ESLint flat config,
  `configs/eslint.strict.mjs`: typescript-eslint `strictTypeChecked`, no `any`, no non-null
  assertions, no unsafe values, exhaustive switches, and no type assertions.
- `test-behavior` refuses, in `*.test.ts(x)`, `*.spec.ts(x)`, `*Test.java`, `*Tests.java`
  and `*IT.java`, a `vi.mock` or `jest.mock` of the test's own module, a Mockito mock or spy
  of the class under test, and a file with test cases but no assertion.
- `deprecated-callers` refuses any use, in another file of the same language, of a name
  marked deprecated: Java `@Deprecated`, or `/** @deprecated */` before a TypeScript export.
  It matches by name, so a different symbol with the same name counts too.
- `schema-debt` refuses a rise in schema debt; see "Schema debt only shrinks".
- `shellcheck` runs `shellcheck -S warning` on `*.sh` and `*.bash` files and on files with no
  extension whose first line is a `sh`, `bash`, `dash` or `ksh` shebang, and reports each
  warning or error as a finding with its `SC` code. When `shellcheck` is not on PATH, the rule
  is skipped with one notice on stderr. A repository that writes `required` in
  `.atlas/shellcheck` makes a missing `shellcheck` fail `atlas lint` instead. A repository
  with no shell files never needs it.

Each finding names the file, the line, the rule and the reason. It exits 1 on findings.

To adopt atlas in a repository that already has findings, run `atlas lint --baseline-write`.
It records each path and rule with its count in `.atlas/lint-baseline`. While that file
exists, `atlas lint` fails only on a path and rule that is new or has more findings than its
baseline, and prints `baseline can shrink:` for counts that dropped, so the file can be
rewritten smaller.

## Back every claim of support with the cases checked

`atlas claims <file>` reads a markdown file, such as a pull request body, and finds claims of
breadth: "supports all", "works for all", "works for every", "every <noun>", "all <noun>
types", "any <noun>", "everywhere", "all flows", "no matter which", "in every case". The three
`<noun>` patterns count only when the same sentence has a support verb: supports, works,
handles, covers, renders, applies, available or compatible. Case is ignored; code fences and
inline code are skipped.

A claim passes only when the list or table right after it names the cases checked, and every
case carries evidence: a markdown link, an `http(s)` URL, or a repository path with a `/`,
in backticks or ending in a file extension or `/`. A claim inside a list item needs its cases
as nested items. If `.atlas/evidence` names one folder, a path or link target must point at
something that exists inside it.

```text
body.md:3: claims: "works for every" is not followed by the cases checked, each with evidence
```

It exits 1 on findings, 0 when clean, and 2 on an error.

## Gate every migration

`.atlas/migrations` turns the gate on. With no file, the gate is off.

```text
path db/migration/*.sql
test db/migration-tests/**
version ^V(\d+)__
rollback (?m)^-- rollback
```

`path` lines are globs for the migration files, where `**` spans folders; `test` lines are
globs for their tests. `version` is a regular expression with one capture group that reads the
version from a file name. `rollback`, optional, is a regular expression every new migration
must match.

`atlas migration check [--base <rev>]` compares HEAD with its merge base with `<rev>`, by
default the remote's default branch. A change that touches no migration prints
`atlas migration: no migration in this change`. Otherwise it refuses, one line each, exit 1:

- any changed file that is neither a migration nor a migration test: a migration ships alone
- a new migration whose version is not above every version on the base, or that shares a
  version with another new one
- a new migration without the `rollback` match, when one is set
- a change to, or removal of, an existing migration: only new files are allowed
- a new table whose closest census match is in a schema debt group

Files inside the folder `.atlas/evidence` names, such as the census and the prosecution, may
ship with the migration. When it passes, it writes the census.

`atlas schema census [--base <rev>] [--out <file>]` builds the schema from every migration
file, in version order: SQL in `.sql` files and in the string literals of any language
(`CREATE TABLE`, `ALTER TABLE ... ADD`, `DROP`, `RENAME`, foreign keys; backticks, quotes and
`IF NOT EXISTS` are fine). For each table and column the change adds, it lists the five
closest existing tables, scored from name tokens, shared columns and shared foreign key
targets, with the reason. A score of 0.50 or more is a close match. If `.atlas/glossary` names
a markdown file, it also lists the glossary terms (`**Term**` or headings) the new names match.
The report goes to `--out`, else `migration-census.md` in the folder `.atlas/evidence` names,
else stdout.

The `migration-prosecutor` agent in `plugin/` reads the diff, the census and the glossary,
argues the migration is unnecessary, and writes `NEEDED` or `NOT NEEDED` with its reasons to
`migration-prosecution.md` in the evidence folder. It fails closed: need is proven, never
assumed.

### Schema debt only shrinks

`.atlas/schema-debt` lists groups of tables that model one concept more than once, and the
debt allowed:

```text
total 1
group address: shipping_addresses customer_address
```

The debt is the sum, over groups, of the tables still in the schema minus one. `atlas lint`
fails with `schema-debt` when it is above `total`, and prints
`schema-debt can shrink: total <n>` when it is below, so the total can be lowered.

## Guard what a coding agent runs

`atlas guard` is a Claude Code `PreToolUse` hook. It reads the hook input on stdin. It stays
silent to allow a command, or prints a deny decision whose reason names the rule:

- `no-merge`: no `gh pr merge`, merge API calls, or pushes to `main` or `master`; merge with
  `atlas merge`, which the guard allows
- direct push: a plain push to a branch named in `.atlas/direct-push`, one per line, is allowed
  when the repository the push runs in (the session directory, `git -C <path>`, or a
  `cd <path> &&` before it) has that file on its remote default branch (`origin/HEAD`, else
  `origin/main`, else `origin/master`); a local copy, committed or not, does not count, and a
  forced or deleting push, or a path the guard cannot read, is still refused
- `no-stash`: no `git stash`, except `list` and `show`
- `no-docker-prune`: no `docker ... prune`
- `guarded-rm`: `rm` arguments are literal paths or start with `"${VAR:?}"`
- `no-heredoc`: no inline heredocs; write the script to a file
- `no-production`: nothing that names an entry in `.atlas/production`, one host or service per
  line, found in the session directory or a parent
- `unreadable`: a command the guard cannot parse is refused, not passed

It also looks inside `$(...)`, `sudo`, `env` and `bash -c '...'`. The plugin in `plugin/` wires
it into Claude Code, with `atlas` on your `PATH`.

## Skills

The plugin in `plugin/` also carries skills:

- `check-understanding`: the user quizzes the agent on an area of their system. The agent
  answers from a claims sheet tagged by source, logs each correction, and writes the fixes to
  the glossary, ADRs, docs or memory only after the user agrees the model is right.
- `ship`: carries a proven, accepted branch to `atlas merge`: a PR body a cold reader can review,
  CI failures, conflicts and review comments.
- `maintain`: runs `atlas maintain sweep`, comments on the open issue for each finding it
  already knows, files one issue per new root cause with the correlated finding from the other
  tool in the same issue, and then asks the owner what should work better and turns each
  answer into a check with a fixture.
- `bug`: from the owner's report to an issue, a reproduction and a test that failed before the
  fix, recorded with `atlas proof red`, then the runner.
- `feature`: from an idea to an approved `atlas:spec` comment, a design, sub-issues with
  `Depends on` lines and a `feature/<n>` branch, then the runner.
- `atlas`: the runner. It reads each node's next gate from `atlas stage --tree`, runs the skill
  that clears it, and keeps going until the tree is closed. A stop case becomes one
  `atlas:question` comment, and the rest of the tree carries on.

### Start work

Plugin skills are invoked as `/<plugin>:<skill>`:

```text
/atlas:bug the export button returns a 500 on the reports page, it should download a CSV
/atlas:feature let an owner pause a schedule without deleting it
/atlas:atlas #42
/atlas:atlas
```

`/atlas:atlas #42` works issue 42's whole tree; with no argument it lists every open question
and every tree in flight.

## Sweep errors and product analytics

`atlas maintain sweep` reads the services a repository lists in `.atlas/maintain` and reports
what went wrong in a window. It only sends GET requests.

```text
rollbar project <account>/<project>
rollbar min-level warning
rollbar environment production
posthog host https://<analytics host>
posthog project <id>
posthog insight <id> <label>
posthog drop-threshold 20%
```

`rollbar environment` and `posthog insight` may repeat; `min-level` defaults to `warning` and
the threshold to 20%. A bad line fails with its line number. Tokens come only from the
environment: `ATLAS_ROLLBAR_TOKEN`, a project access token with read scope, and
`ATLAS_POSTHOG_TOKEN`, a personal API key that can read insights. A configured service with no
token fails before any call, naming the variable.

```sh
atlas maintain sweep [--since 24h] [--out findings.json]
```

- Rollbar: the top active items report, filtered to the minimum level, with each item's
  occurrences in the window. `--since` rounds up to whole hours, from 1 to 168.
- PostHog: each insight's series, comparing its last complete window with the one before it.
  A fall at or past the threshold is a finding. Insights must be trends, or funnels shown as
  conversion over time.
- A Rollbar item and a PostHog drop correlate when their windows overlap and the item's title
  shares a word or path segment with the insight's label.

Each finding has `source`, `key` (stable, such as `rollbar-item-<id>` or
`posthog-insight-<id>`), `title`, `level`, `count`, `first_seen`, `last_seen`, `link` and
`correlates`. With `--out` the JSON goes to the file and a summary to stdout; without it, the
JSON goes to stdout and the summary to stderr. It exits 2 on an error.

## Prove tests passed without rerunning them in CI

`atlas proof` runs a test command from `.atlas/test` on a clean, committed tree. If it passes, it
records the pass on that tree in `refs/notes/proof`. A failing run records nothing. Given a
revision, it proves that commit's tree: in place when it is the clean checkout, otherwise in a
temporary detached worktree that it removes afterwards, so your working tree is never touched.
A tree that already has a pass at the level, or a higher one, is not rerun.

`.atlas/test` holds either one command line, used at every level, or one line per level, from
quickest to most thorough:

```text
fast go test -short ./...
full go test ./...
deep go test -tags integration ./...
```

A file with level lines must name all three.

```sh
atlas proof [--level l] [rev]          # run level l (default fast) on rev (default the clean checkout), record the pass
atlas proof [--level l] --pre-push     # prove every commit a pre-push hook names on stdin
atlas proof verify [--level l] [rev]   # exit 1 unless rev's tree passed at level l or higher
atlas proof red [--base rev] <test>... # record that these tests fail before the fix
atlas proof verify --red [rev]         # exit 1 unless rev's tree has a red proof
atlas proof push origin                # merge in the remote's notes, then push them
atlas proof fetch origin               # fetch the remote's notes
```

`atlas proof red` shows a bug fix's test catches the bug. In a temporary worktree at the commit
before the fix (`HEAD^`, or `--base`), it copies in only the named test files from HEAD and runs
the `fast` command. It records a red proof on HEAD's tree only if that run fails. If the tests
pass before the fix, they do not prove the bug, and it exits 1.

The pre-push hook runs `atlas proof --pre-push` with the lines git gives it, one per pushed ref,
and then `atlas proof push`, so every pushed tree has a `fast` pass, whichever branch is checked
out. It proves each pushed commit's tree once, and skips deletions and refs that are not commits.
CI fetches the notes and runs `atlas proof verify` on the pull request's head, so a change whose
tree was never tested locally cannot merge. Proof is keyed by tree, so a rebase with no
content change keeps it. Notes written before levels existed count as `fast` passes.
`atlas proof push` unions the lines of both sides' notes, so passes that two clones record on the
same tree both survive.

## Record a reviewer's verdict on a tree

`atlas verdict` records whether a reviewer accepted or rejected one work item's change, in
`refs/notes/verdict` on the tree it reviewed. Like proof, a verdict is keyed by tree: a new
commit that changes the tree has no verdict, so an old verdict never counts for new code.

```sh
atlas verdict record accepted|rejected --item <id> --by <agent> --reasons <file> [rev]
atlas verdict verify [--item <id>] [rev]   # exit 1 unless rev's tree is accepted
atlas verdict show [rev]                   # print the note
atlas verdict rejections --item <id>       # how many trees of this item were rejected
atlas verdict push origin                  # merge in the remote's notes, then push them
atlas verdict fetch origin                 # merge in the remote's notes
```

`record` needs a clean, committed tree, and takes one reason per non-empty line of the file, so
keep the file outside the repository. One tree can hold verdicts for several items. A newer
record for the same item replaces the older one; when a merge brings in two, the later one
counts. `verify` without `--item` passes only when every item on the tree is accepted.

Each rejection adds the tree to the item's count in `refs/notes/atlas-items`; a tree counts
once. When an item has been rejected on two trees, `record` still writes the verdict, then exits
3: that is a stop case, and the owner looks at the premise before anyone tries a third fix.
The pre-push hook pushes both refs, and a failed push fails the push.

The plugin's `verifier` agent starts cold, reads the diff, the proof notes, the evidence and
the pull request body, reruns nothing that has proof, and records the verdict. The `critic`
agent argues the case against the change and hands its findings to the verifier; it never
records a verdict.

## Merge only when every gate holds

`atlas merge <pr-number|url> [--dry-run]` is the one route to merge. Run it in a clone of the
pull request's repository. It fetches the default branch, the base, the pull request's head and
the proof and verdict notes from `origin`, then checks each gate at the head commit and prints
one `ok <gate>: <reason>` or `missing <gate>: <reason>` line per gate:

- `ci`: every check run and commit status on the head completed with success, neutral or
  skipped, and there is at least one
- `proof`: the head's tree passed at the level the base needs: the first `level` line in
  `.atlas/merge` whose glob matches the base, else `deep` into the default branch and `full`
  into any other branch
- `verdict`: the head's tree is `accepted` for every item
- `claims`: the pull request body passes `atlas claims`, with evidence paths read at the head
- `migration`: when `.atlas/migrations` is on the default branch or at the head, either the
  change has no migration, or it passes `atlas migration check` against the base, the head's
  `migration-prosecution.md` in the evidence folder ends with the line `NEEDED`, and an owner
  approved the head
- `owner-approval`: needed when the change has a migration, when a `feature/*` branch merges
  into the default branch, when an `approve <branch-glob>` line in `.atlas/merge` matches the
  base, or when the change edits `.atlas/merge`, `.atlas/owners` or `.atlas/migrations`. It
  counts a review that approves the head commit itself, by a login in `.atlas/owners`, and only
  if that owner's latest review is the approval. The pull request's author and the account
  running `atlas merge` never count

`.atlas/merge` and `.atlas/owners` are read from the remote default branch, never from the
working tree or the pull request, so a change cannot lower its own bar. `.atlas/owners` holds
one login per line.

```text
level feature/* full
approve release/*
method squash
```

With any gate missing it exits 1 and merges nothing. With every gate held it runs the merge
with `--match-head-commit`, so a push after the check makes GitHub refuse it, using `method`
from `.atlas/merge` (`squash`, `merge` or `rebase`; default `squash`). `--dry-run` checks and
never merges. An error, such as a closed pull request or a head that moved while it was read,
exits 2.

## Find where a work item stands

`atlas stage` reads an item's state from evidence that already exists, never from labels or
run records. Run it in a clone of the issue's repository; `--json` prints the same as JSON.

```sh
atlas stage <issue>               # #n, owner/repo#n or the issue's URL
atlas stage <issue> --tree        # the issue, its sub-issues and dependencies, dependencies first
atlas stage                       # every open question, oldest first
atlas stage --pr-evidence <pr>    # the Evidence section for the pull request body
```

An issue is a bug when it has the `bug` label or its body holds `<!-- atlas:bug -->`, and a
feature otherwise. Its head is the open pull request that closes it (by the host's closing
references or a `Closes #n` line), else a branch `atlas/<n>-*` or `feature/<n>`. The gates, in
order, each with the skill that produces its evidence:

| Gate | Holds when | Skill |
|---|---|---|
| `spec` (features) | the agent account posted a comment whose first line is `atlas:spec`, and a later comment by an owner has a line that is exactly `approved` | `feature` |
| `red` (bugs) | the head's tree has a red proof | `tdd` |
| `build` | `atlas lint` is clean at the head and its tree passed `fast` | `tdd` |
| `prove` | the tree passed `full`, or the level the pull request's base needs, and the body passes `atlas claims` | `verify` |
| `review` | the tree is `accepted` | `simplify`, then the `verifier` agent |
| `ship` | every `atlas merge` gate holds | `ship` |

When every gate holds, the next step is `atlas merge`. Owners are the logins in
`.atlas/owners` on the default branch; the agent account never counts as one.

Status is `done` (closed, or its pull request merged), `ready`, `waiting-owner` (the spec or
the owner's approval is all that is missing) or `blocked`. A node is blocked by an open
dependency, by an open question (a comment by the agent account starting with
`atlas:question`, open until an owner comments after it), or by two rejected trees for
`issue-<n>` while no question on the issue has been answered.

`--tree` follows sub-issues, the host's blocked-by links and `Depends on #m` or
`Depends on owner/repo#m` lines, across repositories, and refuses a cycle by naming it. The head
gates of an issue in another repository are read in a clone of that repository.

With no issue, `atlas stage` searches each repository listed in `.atlas/repos` on the default
branch, one `owner/repo` per line, or this repository alone without the file.

`--pr-evidence` prints the proof levels and red proof on the head's tree, each verdict and its
reasons, the migration census and prosecution when the head has them, and every file the change
adds or modifies under the evidence folder, linked at the head commit, with images embedded.

## Install the plugins

The repository is a Claude Code plugin marketplace with three plugins:

- `atlas`: the `atlas guard` hook and the `verifier` and `critic` agents, from `plugin/`
- `mattpocock-skills`: Matt Pocock's engineering skills, MIT, pinned to a release
- `pstack`: Lauren Tan's pstack, ported to Claude Code, MIT, pinned to a commit

```sh
claude plugin marketplace add squitoey/atlas
claude plugin install atlas@atlas
claude plugin install mattpocock-skills@atlas
claude plugin install pstack@atlas
```

The outside plugins are installed from their own repositories at the pinned commit; atlas
holds no copy of them. To take a newer version, review it and change the pin in
`.claude-plugin/marketplace.json`.

## Working on atlas

```sh
git config core.hooksPath .githooks
go test ./...
golangci-lint run
```

The hooks run gitleaks and `atlas terms` on every commit, commit message and push. CI runs
the same checks, with the list in the `ATLAS_PRIVATE_TERMS` repository secret.

## License

Apache-2.0
