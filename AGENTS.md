# atlas

This repository is public. Never write anything secret or proprietary in it: no company,
client, product or domain names, no emails, hosts, tokens or internal paths. Anything specific
to one project belongs in that project's `.atlas/` folder, not here.

- Write no comments. The only allowed ones are tool directives (`//go:build`, `//go:generate`,
  `//go:embed`), generated-file headers, and license or legal headers.
- Add no markdown beyond `README.md`, this file, and the skill and agent files that require it.
  Put a rule's reason in its lint message, a behavior's reason in its test name, and history in
  commit messages.
- When the owner corrects you, turn the correction into a check with a fixture that shows it
  fires, in the same change.
- Before you finish, `go test ./...`, `golangci-lint run`, `golangci-lint fmt --diff` and
  `go run ./cmd/atlas lint` must be clean. Run `git config core.hooksPath .githooks` once, so
  every commit runs the leak guard and the lint, and every push records and pushes the test
  proof. CI does not rerun the tests; it checks the proof.
- Work as `squitoey-bot`, never as the owner. A PR merges by itself once CI is green, unless it
  touches a path in `.github/CODEOWNERS`. Those are the hard rules, and they wait for the owner's
  approval. `.github/rulesets/main.json` is the branch ruleset; apply changes to it with
  `gh api -X PUT repos/squitoey/atlas/rulesets/<id> --input .github/rulesets/main.json`.
