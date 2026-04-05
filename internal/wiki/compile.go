package wiki

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexeira/kb/internal/llm"
)

// CompileResult summarises what the compile run produced.
type CompileResult struct {
	NotesCreated int
	NotesUpdated int
	Processed    int // source files marked as processed
	Duration     time.Duration
	InputTokens  int     // 0 when provider does not expose usage
	OutputTokens int     // 0 when provider does not expose usage
	CostUSD      float64 // 0 when provider does not expose cost
}

// Summary returns a human-readable one-liner for TUI and CLI output.
func (r CompileResult) Summary() string {
	return fmt.Sprintf("%d notes created, %d updated, %d sources marked processed",
		r.NotesCreated, r.NotesUpdated, r.Processed)
}

// Compile reads all unprocessed source files (raw/ folder + files tagged raw or
// clippings), passes them to the LLM with the current _index.md as context, and
// writes resulting wiki articles to wiki/<folder>/<slug>.md.
//
// progressFn, if non-nil, is called with short status strings at each stage so
// callers (e.g. the TUI) can surface progress. Pass nil to ignore.
//
// Called by `kb compile` (CLI), the kb_compile MCP tool, and the TUI.
func Compile(vaultPath string, provider llm.Provider, model string, progressFn func(string)) (CompileResult, error) {
	start := time.Now()
	progress := func(s string) {
		if progressFn != nil {
			progressFn(s)
		}
	}

	progress("Finding source files...")
	sourceFiles, err := FindSourceFiles(vaultPath)
	if err != nil {
		return CompileResult{}, err
	}
	if len(sourceFiles) == 0 {
		return CompileResult{}, fmt.Errorf(
			"no unprocessed files found\n" +
				"Add files to raw/, or save clippings with tags: raw or clippings")
	}

	progress(fmt.Sprintf("Running LLM on %d file(s)...", len(sourceFiles)))
	index, _ := ReadIndex(vaultPath)
	prompt := buildCompilePrompt(vaultPath, index, sourceFiles)

	resp, err := provider.Run(prompt, llm.RunOptions{
		Model: model,
		Files: sourceFiles,
	})
	if err != nil {
		return CompileResult{}, fmt.Errorf("LLM compile failed: %w", err)
	}

	progress("Writing wiki articles...")
	result, indexWritten, err := writeWikiArticles(vaultPath, resp.Text)
	if err != nil {
		return result, err
	}
	result.InputTokens += resp.InputTokens
	result.OutputTokens += resp.OutputTokens
	result.CostUSD += resp.CostUSD

	progress("Marking files as processed...")
	for _, src := range sourceFiles {
		if markErr := MarkAsProcessed(src); markErr != nil {
			fmt.Fprintf(os.Stderr, "warning: could not mark %s as processed: %v\n",
				filepath.Base(src), markErr)
		} else {
			result.Processed++
		}
	}

	// Only regenerate the index as a fallback when the LLM didn't include it.
	// If the compile response already wrote _index.md, skip the extra LLM call.
	if !indexWritten {
		progress("Regenerating index...")
		indexResp, indexErr := regenerateIndex(vaultPath, provider, model)
		if indexErr != nil {
			fmt.Fprintf(os.Stderr, "warning: index regeneration failed: %v\n", indexErr)
		} else {
			result.InputTokens += indexResp.InputTokens
			result.OutputTokens += indexResp.OutputTokens
			result.CostUSD += indexResp.CostUSD
		}
	}

	result.Duration = time.Since(start)
	return result, nil
}

// FindSourceFiles returns paths of all files that should be compiled:
//   - Files in raw/ and Clippings/ (any extension)
//   - Files anywhere in the vault with frontmatter tags containing "raw" or "clippings"
//   - Excludes files already tagged "processed"
func FindSourceFiles(vaultPath string) ([]string, error) {
	seen := make(map[string]bool)
	var files []string

	// 1. Files in raw/ and Clippings/ (Obsidian Web Clipper target) not already tagged processed
	for _, dir := range []string{"raw", "Clippings"} {
		target := filepath.Join(vaultPath, dir)
		if _, err := os.Stat(target); os.IsNotExist(err) {
			continue
		}
		out, err := exec.Command("fd", ".", target, "--type", "f").Output()
		if err != nil {
			out, err = exec.Command("find", target, "-type", "f").Output()
			if err != nil {
				return nil, fmt.Errorf("listing %s/: %w", dir, err)
			}
		}
		for _, line := range splitLines(string(out)) {
			if seen[line] || fileIsProcessed(line) {
				continue
			}
			seen[line] = true
			files = append(files, line)
		}
	}

	// 2. Files tagged "raw" or "clippings" anywhere in the vault (rg on frontmatter).
	tagged := findByTag(vaultPath, []string{"raw", "clippings"})
	for _, f := range tagged {
		if seen[f] {
			continue
		}
		fm, err := ReadFrontmatter(f)
		if err != nil {
			continue
		}
		if hasTag(fm.Tags, "processed") {
			continue
		}
		seen[f] = true
		files = append(files, f)
	}

	return files, nil
}

// findByTag uses rg to find markdown files whose frontmatter tags field contains
// any of the given tag names.
func findByTag(vaultPath string, tags []string) []string {
	// Match both inline (tags: clippings) and YAML list (tags:\n  - "clippings") formats.
	pattern := strings.Join(tags, "|")
	out, err := exec.Command(
		"rg", "--files-with-matches", "--ignore-case",
		"--multiline", "--multiline-dotall",
		`(?m)^tags:[\s\S]{0,500}?(- "?(` +pattern+`)"?)`,
		vaultPath,
		"--glob", "*.md",
	).Output()
	if err != nil {
		return nil
	}
	return splitLines(string(out))
}

// hasTag reports whether tag is present in the tags slice (case-insensitive).
func hasTag(tags []string, tag string) bool {
	for _, t := range tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

// fileIsProcessed checks if a file's front matter contains "processed",
// regardless of tag format (inline, JSON array, or YAML list).
func fileIsProcessed(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return hasFrontmatterTag(string(data), "processed")
}

// buildCompilePrompt constructs the LLM prompt for a compile run.
// It includes the current taxonomy/index so the LLM respects the existing structure.
func buildCompilePrompt(vaultPath, currentIndex string, sourceFiles []string) string {
	wikiDir := filepath.Join(vaultPath, "wiki")
	fileList := strings.Join(sourceFiles, "\n  - ")

	return fmt.Sprintf(`You are compiling raw Obsidian notes into an organized personal wiki.

## Current taxonomy (_index.md)

%s

## Wiki directory: %s

## Source files to process

  - %s

## Instructions

For each source file:

1. Read its frontmatter (title, source, author, published, description, tags) and body.

2. Choose a folder in wiki/ that fits the content topic.
   - Match an EXISTING folder from the taxonomy above whenever possible.
   - If no existing folder fits, create a new one (use lowercase-hyphenated names).
   - Example paths: wiki/golang/, wiki/react/hooks/, wiki/tools/cli/

3. Output one wiki article per source file as a fenced markdown block.
   The FIRST comment line must declare the output path relative to the vault root.

Format:

`+"```"+`markdown
<!-- path: wiki/<folder>/<slug>.md -->
---
title: "<from source>"
source: "<from source>"
author: "<from source>"
published: "<from source>"
description: "<from source>"
tags: ["<folder-name>"]
---

# Title

Concise, well-structured note. Include [[backlinks]] to related wiki articles where relevant.
Key concepts, insights, and takeaways from the source.
`+"```"+`

4. After ALL articles, output an updated _index.md in this EXACT format:

`+"```"+`markdown
<!-- path: wiki/_index.md -->
# KB Taxonomy

> Managed automatically by the compile agent. Do not edit manually.
> Last updated: <ISO date>

## Folder Structure

| Folder | Description | Notes |
|--------|-------------|-------|
| `+"`wiki/<folder>/`"+` | <one-line description> | <count> |

## Available Tags

| Tag | Folder | Description |
|-----|--------|-------------|
| `+"`<tag>`"+` | `+"`wiki/<folder>/`"+` | <description> |

## Subdivision Rules

- Tags always mirror the folder the note lives in.
- When a folder reaches ~8 notes and clear sub-topics emerge, create subdirectories.
- `+"`processed`"+` is reserved exclusively for raw files — never use it in wiki notes.
`+"```"+`

Rules for the index:
- Count ALL existing articles per folder (not just ones compiled now).
- Preserve folders already in the taxonomy that you did not touch.
- Do NOT list individual article links — only folders and tags.

Output ONLY the fenced blocks. No commentary before or after.`,
		currentIndex, wikiDir, fileList)
}

// writeWikiArticles parses the LLM response and writes each article to the
// path declared in its <!-- path: ... --> comment.
// Returns the result and whether wiki/_index.md was included in the response
// (so the caller can skip the separate regenerateIndex call).
func writeWikiArticles(vaultPath, llmResponse string) (CompileResult, bool, error) {
	var result CompileResult
	indexWritten := false

	blocks := extractCodeBlocks(llmResponse)
	for _, block := range blocks {
		path, content := parseArticleBlock(block)
		if path == "" {
			continue
		}

		// path is relative to vaultPath (e.g. "wiki/golang/channels.md")
		destPath := filepath.Join(vaultPath, path)

		// Create subdirectory if needed.
		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			return result, false, fmt.Errorf("creating directory for %s: %w", path, err)
		}

		_, statErr := os.Stat(destPath)
		exists := statErr == nil

		if err := os.WriteFile(destPath, []byte(content), 0644); err != nil {
			return result, false, fmt.Errorf("writing %s: %w", path, err)
		}

		if path == "wiki/_index.md" {
			indexWritten = true
		} else if exists {
			result.NotesUpdated++
		} else {
			result.NotesCreated++
		}
	}
	return result, indexWritten, nil
}

// extractCodeBlocks extracts the contents of fenced ``` blocks from text.
func extractCodeBlocks(text string) []string {
	var blocks []string
	lines := strings.Split(text, "\n")
	var current strings.Builder
	inBlock := false

	for _, line := range lines {
		if strings.HasPrefix(line, "```") && !inBlock {
			inBlock = true
			current.Reset()
			continue
		}
		if strings.HasPrefix(line, "```") && inBlock {
			inBlock = false
			blocks = append(blocks, current.String())
			continue
		}
		if inBlock {
			current.WriteString(line)
			current.WriteByte('\n')
		}
	}
	return blocks
}

// parseArticleBlock extracts the <!-- path: ... --> declaration and content.
// Returns ("", "") if the block has no valid path comment.
func parseArticleBlock(block string) (path, content string) {
	lines := strings.SplitN(strings.TrimSpace(block), "\n", 2)
	if len(lines) < 2 {
		return "", ""
	}
	header := strings.TrimSpace(lines[0])
	if !strings.HasPrefix(header, "<!-- path:") {
		return "", ""
	}
	path = strings.TrimSpace(
		strings.TrimSuffix(strings.TrimPrefix(header, "<!-- path:"), "-->"),
	)
	// Reject absolute paths and path traversal.
	if path == "" || filepath.IsAbs(path) || strings.Contains(path, "..") {
		return "", ""
	}
	return path, lines[1]
}

// regenerateIndex asks the LLM to rewrite _index.md. Called after every compile.
// Returns the LLM Response so the caller can accumulate token counts.
func regenerateIndex(vaultPath string, provider llm.Provider, model string) (llm.Response, error) {
	wikiDir := filepath.Join(vaultPath, "wiki")
	out, err := exec.Command("fd", "--extension", "md", ".", wikiDir, "--exclude", "_index.md").Output()
	if err != nil {
		out, err = exec.Command("find", wikiDir, "-name", "*.md", "-not", "-name", "_index.md").Output()
		if err != nil {
			return llm.Response{}, nil // no articles yet, nothing to index
		}
	}

	files := splitLines(string(out))
	if len(files) == 0 {
		return llm.Response{}, nil
	}

	prompt := `You are maintaining a personal knowledge base index (_index.md).
Given the following wiki articles, produce a concise index with:
1. Articles grouped by their wiki subfolder
2. One-line description per article
3. [[wikilink]] to each article
Output only the Markdown content, no code fences.`

	resp, err := provider.Run(prompt, llm.RunOptions{Model: model, Files: files})
	if err != nil {
		return llm.Response{}, err
	}
	return resp, WriteIndex(vaultPath, resp.Text)
}

// splitLines splits newline-separated output and removes empty entries.
func splitLines(s string) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}
