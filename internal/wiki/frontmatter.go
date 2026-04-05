package wiki

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Frontmatter holds the parsed YAML front matter of an Obsidian note.
type Frontmatter struct {
	Title       string
	Source      string
	Author      string
	Published   string
	Description string
	Tags        []string
}

// hasFrontmatter reports whether data starts with a YAML front matter block.
// Uses the same 32-byte tolerance window as hasFrontmatterTag.
func hasFrontmatter(data string) bool {
	const searchWindow = 32
	if len(data) > searchWindow {
		data = data[:searchWindow]
	}
	return strings.Contains(data, "---")
}

// hasFrontmatterTag reports whether the file content has the given tag in its
// frontmatter. Tolerates leading junk bytes before the opening "---" (e.g. a
// stray character from a corrupted save) by searching within the first 32 bytes.
// Works even when the closing --- is missing (Obsidian Web Clipper omits it).
func hasFrontmatterTag(content, tag string) bool {
	const searchWindow = 32
	window := content
	if len(window) > searchWindow {
		window = content[:searchWindow]
	}
	start := strings.Index(window, "---")
	if start < 0 {
		return false
	}
	content = content[start:]

	scan := content
	if idx := strings.Index(content[3:], "\n---"); idx >= 0 {
		scan = content[:3+idx]
	} else if len(scan) > 4000 {
		scan = scan[:4000]
	}
	return strings.Contains(strings.ToLower(scan), tag)
}

// parseTags extracts the tags from a raw YAML value string.
// Handles three Obsidian formats:
//
//	tags: clippings              → ["clippings"]
//	tags: ["clippings", "raw"]   → ["clippings","raw"]
//	tags:\n  - clippings         → ["clippings"]   (multiline, handled upstream)
func parseTags(raw string) []string {
	raw = strings.TrimSpace(raw)
	// JSON/inline array: ["a","b"] or [a, b]
	if strings.HasPrefix(raw, "[") {
		raw = strings.Trim(raw, "[]")
		var tags []string
		for _, t := range strings.Split(raw, ",") {
			t = strings.Trim(strings.TrimSpace(t), `"'`)
			if t != "" {
				tags = append(tags, t)
			}
		}
		return tags
	}
	// Single value
	if raw != "" {
		return []string{strings.Trim(raw, `"'`)}
	}
	return nil
}

// ReadFrontmatter extracts key properties from an Obsidian note's front matter.
// Returns zero-value Frontmatter if no front matter is present.
func ReadFrontmatter(path string) (Frontmatter, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Frontmatter{}, err
	}
	return parseFrontmatter(string(data)), nil
}

func parseFrontmatter(content string) Frontmatter {
	var fm Frontmatter
	if !hasFrontmatter(content) {
		return fm
	}

	// Find the closing ---
	rest := strings.TrimLeft(content, "\n")
	rest = strings.TrimPrefix(rest, "---\n")
	end := strings.Index(rest, "\n---")
	if end == -1 {
		return fm
	}
	block := rest[:end]

	// Parse line by line. Multiline YAML lists (- item) are collected under the
	// last seen key.
	lines := strings.Split(block, "\n")
	var currentKey string
	var listItems []string

	flush := func() {
		if currentKey == "tags" && len(listItems) > 0 {
			fm.Tags = listItems
		}
		listItems = nil
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "  - ") || strings.HasPrefix(line, "- ") {
			// YAML list item
			item := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "  - "), "- "))
			item = strings.Trim(item, `"'`)
			listItems = append(listItems, item)
			continue
		}

		// Key: value line
		idx := strings.Index(line, ":")
		if idx == -1 {
			continue
		}
		flush()
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		currentKey = key

		switch key {
		case "title":
			fm.Title = strings.Trim(val, `"'`)
		case "source":
			fm.Source = strings.Trim(val, `"'`)
		case "author":
			fm.Author = strings.Trim(val, `"'`)
		case "published":
			fm.Published = strings.Trim(val, `"'`)
		case "description":
			fm.Description = strings.Trim(val, `"'`)
		case "tags":
			if val != "" {
				fm.Tags = parseTags(val)
			}
		}
	}
	flush()

	return fm
}

// MarkAsProcessed adds "processed" to a file's tags, preserving existing tags.
// It tries the Obsidian CLI first (safe, format-preserving) and falls back to
// direct file editing when the CLI is unavailable or Obsidian is not running.
// vaultPath is needed to compute the vault-relative path for the CLI.
func MarkAsProcessed(vaultPath, filePath string) error {
	// Parse current tags so we can build the new list.
	fm, _ := ReadFrontmatter(filePath)
	newTags := appendTag(fm.Tags, "processed")

	// Try Obsidian CLI first.
	if err := markProcessedViaCLI(vaultPath, filePath, newTags); err == nil {
		return nil
	}

	// Fallback: edit the file directly.
	return markProcessedDirect(filePath, newTags)
}

// markProcessedViaCLI delegates the tag update to the Obsidian CLI.
// Requires Obsidian to be running; returns an error if unavailable.
func markProcessedViaCLI(vaultPath, filePath string, newTags []string) error {
	if _, err := exec.LookPath("obsidian"); err != nil {
		return err
	}
	relPath, err := filepath.Rel(vaultPath, filePath)
	if err != nil {
		return err
	}
	value := strings.Join(newTags, ",")
	out, err := exec.Command("obsidian", "property:set",
		"name=tags",
		"value="+value,
		"type=list",
		"path="+relPath,
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("obsidian CLI: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// markProcessedDirect edits the file's frontmatter directly in Go.
func markProcessedDirect(filePath string, newTags []string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	content := string(data)
	if !hasFrontmatter(content) {
		tagLine := `tags: ["` + strings.Join(newTags, `", "`) + `"]`
		content = "---\n" + tagLine + "\n---\n" + content
	} else {
		content = replaceFrontmatterTags(content, newTags)
	}
	return os.WriteFile(filePath, []byte(content), 0644)
}

// appendTag returns tags with tag appended if not already present.
func appendTag(tags []string, tag string) []string {
	for _, t := range tags {
		if strings.EqualFold(t, tag) {
			return tags
		}
	}
	return append(tags, tag)
}

// replaceFrontmatterTags rewrites the tags field in YAML front matter.
// Handles all three Obsidian tag formats.
func replaceFrontmatterTags(content string, newTags []string) string {
	if !hasFrontmatter(content) {
		return content
	}

	tagLine := `tags: ["` + strings.Join(newTags, `", "`) + `"]`

	// Case 1: inline tags: value
	reInline := regexp.MustCompile(`(?m)^tags:.*$`)
	if reInline.MatchString(content) {
		// Also remove any following list items that belonged to tags
		reWithList := regexp.MustCompile(`(?m)^tags:.*(\n[ \t]*-[^\n]*)*`)
		return reWithList.ReplaceAllString(content, tagLine)
	}

	// Case 2: no tags key at all — insert before closing ---
	// Find the front matter close
	parts := strings.SplitN(content, "\n---", 2)
	if len(parts) == 2 {
		return parts[0] + "\n" + tagLine + "\n---" + parts[1]
	}

	return content
}
