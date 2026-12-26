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
  symlink, and `SKILL.md` and agent files under `plugin/`. A repository can allow more with
  globs, one per line, in `.atlas/markdown-allowlist`.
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

## Guard what a coding agent runs

`atlas guard` is a Claude Code `PreToolUse` hook. It reads the hook input on stdin. It stays
silent to allow a command, or prints a deny decision whose reason names the rule:

- `no-merge`: no `gh pr merge`, merge API calls, or pushes to `main` or `master`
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

## Prove tests passed without rerunning them in CI

`atlas proof` runs a test command from `.atlas/test` on a clean, committed tree. If it passes, it
records the pass on that tree in `refs/notes/proof`. A failing run records nothing.

`.atlas/test` holds either one command line, used at every level, or one line per level, from
quickest to most thorough:

```text
fast go test -short ./...
full go test ./...
deep go test -tags integration ./...
```

A file with level lines must name all three.

```sh
atlas proof [--level l]                # run level l (default fast), record the pass for HEAD's tree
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

The pre-push hook runs `atlas proof` and `atlas proof push`, so every pushed tree has a `fast`
pass. CI fetches the notes and runs `atlas proof verify` on the pull request's head, so a change
whose tree was never tested locally cannot merge. Proof is keyed by tree, so a rebase with no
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
