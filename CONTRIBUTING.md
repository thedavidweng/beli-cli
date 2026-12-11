# Contributing to beli-cli

## Prerequisites

- [Go](https://go.dev/dl/) 1.27.4 or later
- [mise](https://mise.jdx.dev/) (installs pinned `gofumpt`, `golangci-lint`, `hk`, `jactionlint`, and `zizmor`)

## Local Workflow

```shell
mise install
mise run gate
```

`mise run gate` runs `fmt`, `build`, `test`, `lint`, `lint-workflows`, and `conventions`. The `hk` pre-push hook enforces `mise run gate` before pushing.

## Adding a Command

1. Add the typed method to `internal/beli/` and cover its HTTP contract with `httptest`.
2. Wire the Cobra command in `internal/cli/` using `g.emit()` for output and `g.guardWrite()` for every remote write or delete.
3. Update `COMMANDS.md` and `JSON_SCHEMA.md` in the same commit.
4. Keep non-test comments under 5% of non-blank lines; explain why, never what.
5. Never commit credentials, session tokens, personal export data, or machine-specific paths.

## Pull Requests

- Use Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`).
- Squash-merge PRs so `release-please` generates clean changelogs.
