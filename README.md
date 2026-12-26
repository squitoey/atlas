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

## Guard what a coding agent runs

`atlas guard` is a Claude Code `PreToolUse` hook. It reads the hook input on stdin. It stays
silent to allow a command, or prints a deny decision whose reason names the rule:

- `no-merge`: no `gh pr merge`, merge API calls, or pushes to `main` or `master`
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

`atlas proof` runs the one command in `.atlas/test` on a clean, committed tree. If it passes, it
records a note on that tree in `refs/notes/proof`. A failing run records nothing.

```sh
atlas proof                 # run the tests, record a pass for HEAD's tree
atlas proof push origin     # merge in the remote's notes, then push them
atlas proof fetch origin    # fetch the remote's notes
atlas proof verify [rev]    # exit 1 unless rev's tree has a passing note
```

The pre-push hook runs `atlas proof` and `atlas proof push`. CI fetches the notes and runs
`atlas proof verify` on the pull request's head, so a change whose tree was never tested
locally cannot merge. Proof is keyed by tree, so a rebase with no content change keeps it.

## Install the plugins

The repository is a Claude Code plugin marketplace with three plugins:

- `atlas`: the `atlas guard` hook, from `plugin/`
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
