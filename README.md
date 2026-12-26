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

`atlas lint` checks every tracked or new file in the repository, skipping `testdata/`:

- `no-comments` refuses Go comments. Tool directives, generated-file headers, and license
  headers above the package clause are allowed.
- `markdown-allowlist` refuses markdown other than `README.md`, `AGENTS.md`, a `CLAUDE.md`
  symlink, and `SKILL.md` and agent files under `plugin/`. A repository can allow more with
  globs, one per line, in `.atlas/markdown-allowlist`.
- `schema-debt` refuses a rise in schema debt; see "Schema debt only shrinks".

Each finding names the file, the line, the rule and the reason. It exits 1 on findings.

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

When it passes, it writes the census.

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
