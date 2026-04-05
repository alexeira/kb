# kb — Agent Onboarding

## What is this project

`kb` is an open source CLI + MCP server written in Go that manages a Personal Knowledge Base
stored as Markdown files in an Obsidian vault. It compiles raw source documents into an
interconnected wiki using an LLM, and exposes that wiki to Claude Code and OpenCode as MCP tools.

Module: `github.com/alexeira/kb`

## Project map

```
cmd/kb/main.go          Cobra root + subcommand wiring (thin layer, no logic here)
internal/config/        TOML config at ~/.config/kb/config.toml — load/save/encrypt
internal/vault/         Vault detection, git ops (sync), stats (fd + filepath.WalkDir fallback)
internal/llm/           Provider interface: CLI delegate (claude/opencode/codex) + API direct
internal/wiki/          Core logic: compile, query, lint, _index.md management
internal/obsidian/      Obsidian URI opener (obsidian://open)
internal/mcp/           MCP server on stdio — 6 tools that delegate to wiki/ and vault/
internal/tui/           Bubbletea TUI — dashboard, setup wizard, interactive query
plugins/claude-code/    Claude Code plugin (.claude-plugin/plugin.json + .mcp.json)
plugins/opencode/       OpenCode equivalent
skills/                 Project-specific agent skills (load these, not the global ones)
```

## How to build and verify

```bash
go build ./...          # must pass with zero errors
go vet ./...            # must pass clean
go test ./...           # all tests must pass
```

Run the binary after building:
```bash
go run ./cmd/kb         # opens TUI (no args)
go run ./cmd/kb init /tmp/test-vault
go run ./cmd/kb config
```

## Key architecture decisions

- **No database.** The wiki IS the database. `wiki/_index.md` is the LLM-maintained index.
- **No logic in cmd/.** All logic lives in `internal/`. `cmd/kb/main.go` only wires Cobra commands.
- **MCP tools are thin wrappers.** `internal/mcp/tools.go` delegates 100% to `internal/wiki/`
  and `internal/vault/`. No business logic lives in the MCP layer.
- **Every command works headlessly.** All subcommands accept `--no-tui` for MCP and scripting use.
- **Optional dependencies never fail.** If `fd`, `rg`, or `bat` are not installed, fall back to
  stdlib and print one suggestion to stderr. The operation must complete regardless.

## How to find deeper context

Before starting work, read the relevant doc based on your task:

| Task | Read first |
|---|---|
| Any file in `internal/tui/` | `skills/golang-bubble-tea/SKILL.md` + `skills/kb-tui-quality/SKILL.md` |
| LLM provider wiring | `internal/llm/provider.go` (interface definition) |
| MCP tool signatures | `internal/mcp/tools.go` |
| Config schema | `internal/config/config.go` (Config struct) |
| Vault git operations | `internal/vault/git.go` (SyncResult struct) |

## TUI contract (non-negotiable)

When touching `internal/tui/`, load `skills/golang-bubble-tea/SKILL.md` first.
The binding rules are: `tea.KeyMsg` (v1 API), all screens as `Screen` iota constants,
all styles defined only in `styles.go`, all async ops via `tea.Cmd` + result message.

## Go version and tooling

- Go 1.24+
- `gofmt` and `go vet` must pass before any commit
- No external linters required — `go vet` is the gate
