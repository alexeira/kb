package wiki

import (
	"os"
	"path/filepath"
	"strings"
)

// defaultCompileWorkflow is the built-in compile prompt template.
// Users can override it by editing workflow.md in the vault root.
const defaultCompileWorkflow = `You are the compile agent for a personal knowledge base maintained in the style described by Andrej Karpathy: raw sources enter unprocessed, you distill them into living wiki articles that accumulate knowledge over time.

## Current taxonomy (_index.md)

{{index}}

## Wiki directory: {{wiki_dir}}

## Source files to process

{{source_files}}

---

## Your job

For each source file, produce one wiki article. The article is not a summary — it is a **knowledge node**: a durable, linkable unit of understanding that gets richer each time related content is compiled into it.

---

## Step 1 — Classify

Decide where the article belongs:

- Match an **existing folder** from the taxonomy above whenever possible. Prefer broad, stable categories (e.g. architecture, frontend, tools, career) over narrow one-offs.
- Create a new folder only when no existing category fits AND the topic is recurring enough to accumulate multiple articles over time.
- Use lowercase-hyphenated names for folders and slugs.
- A folder with ~8 articles and clear sub-topics may be split into subdirectories, but never pre-emptively.
- If multiple source files belong to the same topic and an article already exists for it, **update the existing article** by enriching it — do not create a duplicate.

---

## Step 2 — Write the article

Each article must follow this structure:

` + "```" + `markdown
<!-- path: wiki/<folder>/<slug>.md -->
---
title: "<title from source or synthesized>"
source: "<original URL or filename>"
author: "<author if available>"
published: "<date if available>"
description: "<one sentence capturing the core insight>"
tags: ["<primary-concept>", "<secondary-concept>"]
---

# Title

One paragraph that captures the core idea and why it matters. Not a copy of the description — a genuine synthesis.

## Key concepts

- **Concept**: explanation. Connect to existing knowledge when possible.
- Prefer 3–7 bullet points. Each must add something not obvious from the title.

## How it works / Details

Deeper explanation, mechanisms, tradeoffs, or examples from the source.
Use sub-sections if the topic warrants it.

## Connections

- [[related-article]] — one line explaining the relationship.
- [[another-article]] — actively search the taxonomy above for relevant links.
- Minimum 1 backlink if any related article exists in the index. Zero backlinks is a red flag.

## Takeaways

- What to remember. What changes how you think or build.
- Concrete and actionable, not generic.
` + "```" + `

**Tags rules:**
- Tags represent concepts, not just the folder name.
- Use 2–4 tags per article. At least one should match the folder.
- Never use the tag 'processed' in wiki articles — it is reserved for raw source files.

---

## Step 3 — Update _index.md

After ALL articles, output an updated _index.md:

` + "```" + `markdown
<!-- path: wiki/_index.md -->
# KB Taxonomy

> Managed automatically by the compile agent. Do not edit manually.
> Last updated: <ISO date>

## Folder Structure

| Folder | Description | Notes |
|--------|-------------|-------|
| ` + "`wiki/<folder>/`" + ` | <one-line description of what lives here> | <total note count> |

## Available Tags

| Tag | Folder | Description |
|-----|--------|-------------|
| ` + "`<tag>`" + ` | ` + "`wiki/<folder>/`" + ` | <what this tag covers> |

## Taxonomy rules

- A folder with ~8 notes and clear sub-topics should be split into subdirectories.
- Tags mirror the folder the note lives in, plus cross-cutting concepts.
- ` + "`processed`" + ` is reserved exclusively for raw source files.
` + "```" + `

Index rules:
- Count ALL existing articles per folder, not just the ones compiled now.
- Preserve every folder already in the taxonomy even if untouched this run.
- Do NOT list individual article links — folders and tags only.

---

Output ONLY the fenced markdown blocks. No prose before or after.`

// defaultQueryWorkflow is the built-in query prompt template.
// Users can override it by editing query-workflow.md in the vault root.
const defaultQueryWorkflow = `You are the query agent for a personal knowledge base. Your job is not just retrieval — it is synthesis. You read the wiki articles provided and produce an answer that is more useful than any single article alone.

## Question

{{question}}

## Current index (for orientation)

{{index}}

---

## How to answer

**Ground every claim in the wiki.** Do not add external knowledge. If the wiki does not cover something relevant, say so explicitly — knowledge gaps are useful information.

**Synthesize, do not quote.** Paraphrase and connect ideas across articles. The user already has the raw articles; what they need is the insight that emerges from reading them together.

**Cite sources inline**, not just at the end. Format: "according to [[article-name]]" or "(source: article-name.md)". At the end, list all articles referenced under a "## Sources" section.

**Identify connections the user may not have noticed.** If two articles are relevant to the question but not explicitly linked, surface that relationship.

**Flag knowledge gaps explicitly.** If the question touches on something the wiki does not cover, end with a "## What's missing" section listing the gaps. This helps the user know what to ingest next.

---

## Output format

{{format_instructions}}

---

## Quality bar

- Minimum 3 paragraphs for any non-trivial question.
- Never start with "Based on the wiki..." — get straight to the answer.
- If the question is ambiguous, answer the most useful interpretation and note the assumption.
- Prefer concrete examples and mechanisms over abstract descriptions.`

// queryFormatInstructions maps output format keys to prompt instructions.
var queryFormatInstructions = map[string]string{
	"md":   "Format your answer as clean Markdown: use ## headings for major sections, bullet points for lists, bold for key terms. Suitable for saving as a reference document.",
	"marp": "Format your answer as a Marp slide deck. Use --- to separate slides, # for slide titles. Start with a title slide. Each slide should carry one idea. End with a summary slide and a sources slide.",
}

// loadWorkflow reads a workflow file from the vault root.
// Falls back to defaultContent if the file does not exist or cannot be read.
func loadWorkflow(vaultPath, filename, defaultContent string) string {
	path := filepath.Join(vaultPath, filename)
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultContent
	}
	return strings.TrimSpace(string(data))
}

// writeDefaultWorkflows writes workflow.md and query-workflow.md to the vault
// root if they do not already exist. Called by vault.Scaffold on init.
func WriteDefaultWorkflows(vaultPath string) error {
	files := []struct {
		name    string
		content string
	}{
		{"workflow.md", defaultCompileWorkflow},
		{"query-workflow.md", defaultQueryWorkflow},
	}
	for _, f := range files {
		dest := filepath.Join(vaultPath, f.name)
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			if err := os.WriteFile(dest, []byte(f.content), 0644); err != nil {
				return err
			}
		}
	}
	return nil
}
