---
name: kb-sync
description: Commit and push all vault changes to the remote git repository.
user-invocable: true
---

Use the `kb_sync` MCP tool to stage, commit, rebase, and push vault changes.

Parameters:
- `message` (optional): Git commit message. Defaults to "kb sync".

The tool returns:
- `committed`: Whether changes were committed
- `pushed`: Whether changes were pushed to the remote
- `conflicts`: Whether merge conflicts were detected

If `conflicts` is true, inform the user to resolve them manually and run sync again.
