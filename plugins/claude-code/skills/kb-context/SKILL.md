---
name: kb-context
description: >
  Read personal knowledge base. Auto-invoke when the user asks about personal
  habits, routines, configurations, concepts, or anything not in the current codebase.
user-invocable: false
---

You have access to the user's personal knowledge base via the kb MCP tools.

When asked about personal topics not found in the current project:
1. Use `kb_status` to verify the vault is available.
2. Use `kb_query` with the relevant question.
3. Synthesize the answer and ALWAYS cite the source `.md` filename at the end.

NEVER use cat/grep/find/ls to access the vault. The kb MCP tools handle all file access.

If `kb_status` returns an error, inform the user to run `kb init` or `kb config` first.
