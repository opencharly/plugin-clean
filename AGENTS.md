# AGENTS.md — plugin-clean

Standalone plugin repo owning the externalized `charly clean` command
(`subcommand:clean`) and the retention engine behind it. The plugin is the Go module
`github.com/opencharly/plugin-clean` at the repository root, and the root `charly.yml` is
its plugin candy: `module:`, `provide:` and the `step:` checks (DESIGN §4.1).

Canonical files:

- `charly.yml` — the `plugin-clean:` plugin candy (`module:`, `provide:`, `step:`) and the
  `clean` skill node.
- `plugin.go` / `runrow.go` — `NewMeta()` / `NewServer()` and the `run` row.
- `command.go` — the `charly clean` kong CLI tree.
- `retention.go` — the retention engine.
- `schema/clean.cue` — the self-contained plugin schema.
- `.github/workflows/tag-on-merge.yml` — the CalVer tag at every merge commit.
- `README.md` — user overview only; never agent guidance.

## Load these skills first (R0)

- `/charly-core:clean` — the `charly clean` reference (the local document's
  `section.operations.retention`, image-tag pruning, `.check` run cleanup). Load before
  changing the categories or the retention engine.
- `/charly-internals:plugin` — the plugin authoring reference: the plugin
  candy (`module:`, `provide:`), the method-table server, the per-plugin CUE-schema
  contract.
- `/charly-internals:git-workflow` — before any git/PR action.

## Build / validate / test

- `go build ./...` at the repo root — compile the plugin module.
- `go test ./...` at the repo root — the plugin's Go tests (the
  retention engine, the `--cache` CAS GC, the multi-tag/floor cases).
- `charly box validate` at the repo root — the structural check (the candy +
  `plugin:` block, CUE schema).
- The merge gate is the **org-wide** `charly/pr-validator` (required check
  `validate / validate`, defined in `opencharly/.github`); this repo has **no**
  per-repo candy gate.
- The R10 witness is the disposable `check-commands-local` bed (in
  `opencharly/charly`): `charly clean --dry-run` / `--deep --dry-run` exit 0.

## Modify this repo

- Edit the `plugin-clean:` plugin candy, the Go source, and `schema/clean.cue`
  **together** — the schema is the single source for the plugin's served
  declaration surface.
- The retention engine is this plugin's own: `charly clean` calls it in-package, and no other
  plugin reaches it. Keep one implementation (R3).

## Landing

- PR-only. Every change lands through a pull request; the org-required
  `charly/pr-validator` validates the diff and body and arms native auto-merge on
  PASS. Direct pushes to `main` are blocked.
- History is `git log`: one squash commit per PR, whose message is the PR title and
  body, at its CalVer tag.
- The authoritative rulebook is the umbrella `AGENTS.md` in
  `opencharly/opencharly` and `charly/AGENTS.md` in the charly repo. Do not
  restate its rules here.
