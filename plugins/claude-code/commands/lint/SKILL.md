---
name: kb-lint
description: Check the knowledge base wiki for broken links, orphan notes, and quality issues.
user-invocable: true
---

Use the `kb_lint` MCP tool to run a health check on the wiki.

The tool returns a list of issues with:
- `file`: The affected wiki article
- `type`: Issue category — `broken-link`, `orphan`, `llm:contradiction`, `llm:gap`, etc.
- `description`: Human-readable explanation

Present the results as a formatted list. If no issues are found, confirm the wiki is healthy.
