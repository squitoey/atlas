# atlas plan

This is a working plan. It is deleted in the change that adds the markdown-allowlist rule
(build step 2), because that rule refuses it. Before then, the remaining steps become GitHub
issues on this repo.

atlas holds everything that supports AI-assisted development: the `atlas` CLI, the lint rules,
the agent hooks, and the generic skills and agents. Any repo can pull it in.

## Rules for this repo

- **Public, so nothing secret or proprietary.** No company, client, product or domain names, no
  emails, hosts, tokens, internal paths or business rules. Project-specific rules live in each
  consuming repo's `.atlas/` folder, never here.
- **No comments.** The only exceptions are tool directives (`//go:build`, `//go:generate`,
  `//go:embed`), generated-file headers, and license or legal headers (such as SPDX lines).
- **Minimal markdown.** A rule's reason goes in its lint message, a behavior's reason in its test
  name, and history in commit messages.
- **Each correction becomes a rule** with a fixture showing it fires, in the same change.
- **atlas lints itself** with its own rules from the first commit.

## Leak guard, before any content

- gitleaks runs on every commit hook and in CI.
- A private-terms check refuses any commit or PR that contains a listed term. The list itself
  stays private:
  - Locally it lives in `~/.config/atlas/private-terms`, outside the repo.
  - CI reads it from a GitHub Actions secret.
- Both checks fail closed. If the list is missing, the commit is refused, not skipped.

## Layout

```
cmd/atlas/            the CLI
internal/lint/        analyzers, one package per rule, each with testdata/ fixtures
internal/guard/       agent hook decisions (allow, deny, reason)
internal/proof/       run tests, write and verify proof notes
plugin/               Claude Code plugin: hooks.json → atlas guard, skills/, agents/
.atlas/               atlas's own config, dogfooded
AGENTS.md             the one agent file; CLAUDE.md is a symlink to it
README.md             install and use
```

## CLI

- **`atlas lint`.** Our analyzers run beside golangci-lint. Each rule has a stable id, a message
  that says why, and fixtures. Repos can add their own rules in `.atlas/`.
- **`atlas guard`.** The hook entry point for agents. It reads the hook JSON on stdin and answers
  allow or deny with a reason. First rules:
  - no merges
  - no `git stash`
  - no global `docker prune`
  - only guarded `rm`
  - no inline heredocs
  - no commands against a host or service the repo's `.atlas/` marks as production
- **`atlas proof`.** Runs the repo's tests locally and writes the result to `refs/notes/proof`,
  keyed by tree hash. Only the hook writes it. `atlas proof verify` in CI checks that the note
  matches the PR head tree. Reviewers read the proof and don't rerun the tests.

## CI

- Lint, leak guard and `atlas proof verify`. No test reruns.

## Distribution

- `go install github.com/squitoey/atlas/cmd/atlas@latest`, plus release binaries from goreleaser.
- The repo is its own Claude Code plugin marketplace.
- Agent-neutral: the CLI does the work and each agent gets a thin adapter. Claude Code first,
  Codex later.

## Contents

- **Skills, made generic:** `grilling`, `tdd`, `codebase-design`, `domain-modeling`, `to-spec`,
  `handoff`, `wait-what`.
- **Generic make targets,** if they read cleanly without project details.
- **Later:** a generic agent work queue (claim, gates, verifier), once v1 is stable.

## Build order

1. The leak guard and an empty skeleton that lints itself. Done: `atlas terms`, the git hooks
   and CI.
2. `atlas lint`, with the no-comments and markdown-allowlist rules.
3. `atlas guard` and the Claude Code hooks.
4. `atlas proof` and its CI check.
5. Move the skills and agents in.
6. Set up the first consuming repo on atlas.

## Open

- **Markdown allowlist.** `README.md` and `AGENTS.md`, plus `SKILL.md` and agent files, whose
  format requires markdown.
- **Where the private-terms list lives** (the recommendation is above).
- **The work queue move:** later, or part of v1.
