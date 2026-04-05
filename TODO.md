# TODO

## Ingest

- [ ] Convert HTML to clean Markdown on `kb ingest <url>` — use `pandoc` or a readability-based approach, generate frontmatter (title, source, author, description) so the output matches what Web Clipper produces
- [ ] Support ingesting GitHub repos (clone → extract README + key files)
- [ ] Support ingesting PDFs

## Query

- [ ] Stream output to terminal instead of waiting for full response
- [ ] `--out` flag to save result as a wiki article (filed back into wiki/)
- [ ] Charts output format (mermaid diagrams) in addition to Markdown and Marp slides

## Lint

- [ ] Interactive mode: scroll issues, press Space/Enter to act on one, Tab to choose action
- [ ] Delegate fixes to LLM — broken links suggest target articles to create, orphans suggest which articles should link to them
- [ ] Structural checks: find inconsistencies between articles, suggest missing connections, impute missing data

## Plugins

- [ ] Polish Claude Code plugin — hooks, agents, clean public-facing config
- [ ] Polish OpenCode plugin
- [ ] Polish Codex plugin
- [ ] Add support for more providers: Cursor, Windsurf, VS Code + GitHub Copilot, Zed, Gemini CLI, Kimi CLI

## CLI

- [ ] Add icon and polish TUI colors
- [ ] Configure release pipeline for multiple platforms (linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64)

## Landing

- [ ] Simple landing page with icons and a screenshot of the TUI

## Architecture gaps (from design diagram)

- [ ] **Search UI** — currently only TUI + CLI; diagram calls for a web search interface over the wiki
- [ ] **Ingest: repos** — clone a GitHub repo and extract README + key files into raw/
- [ ] **Ingest: PDFs and images** — currently only HTML and local files are supported
- [ ] **Lint: smart checks** — find inconsistencies between articles, suggest missing connections, impute missing data (needs LLM, but should be actionable not just reported)
- [ ] **Charts output** — generate mermaid or matplotlib charts from query results, filed back into wiki/
- [ ] **Visualizations in Obsidian** — surface charts and slides alongside raw data and wiki inside the vault
- [ ] **Synthetic data gen** — future: generate training data from the wiki for fine-tuning
