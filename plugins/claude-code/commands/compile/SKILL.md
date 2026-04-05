---
name: kb-compile
description: Compile raw source documents in the knowledge base vault into wiki articles.
user-invocable: true
---

Use the `kb_compile` MCP tool to process all files in `raw/` and generate interconnected wiki articles in `wiki/`.

Parameters:
- `model` (optional): LLM model shorthand — `haiku` (fastest), `sonnet` (balanced), `opus` (best quality)

After compiling, run `kb_status` to confirm the updated wiki note count.
