# Contributing to kb

## Before you open a PR

- Check existing issues and PRs to avoid duplicates.
- For non-trivial changes, open an issue first to discuss the approach.
- For bugs, include a reproduction (vault structure, command run, output).

## Workflow

1. Fork the repo and create a branch from `main`.
2. Make your changes. Run `go build ./...`, `go vet ./...`, and `go test ./...` — all must pass.
3. Keep commits focused. One logical change per commit.
4. Open a PR against `main` with a clear description of what and why.

## Code style

- `gofmt` before committing. No exceptions.
- No logic in `cmd/` — it belongs in `internal/`.
- If you touch `internal/tui/`, read `skills/golang-bubble-tea/SKILL.md` first.

## What gets merged

- Bug fixes with a clear reproduction.
- Features aligned with the project goals (CLI + MCP for personal knowledge bases).
- Improvements that don't add complexity without proportional value.

Speculative features, large refactors without prior discussion, and changes that break the no-database / no-external-dependencies philosophy will be declined.
