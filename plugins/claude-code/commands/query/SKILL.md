---
name: kb-query
description: Query the personal knowledge base wiki with a natural language question.
user-invocable: true
---

Use the `kb_query` MCP tool to answer a question against the wiki.

Parameters:
- `question` (required): The question to answer
- `output_format` (optional): `text` (default) | `md` | `marp` (slide deck)

The tool returns:
- `answer`: The LLM-generated response citing source files
- `sources`: List of wiki files consulted

Always surface the source filenames to the user so they can verify the answer.
