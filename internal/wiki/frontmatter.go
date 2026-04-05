package wiki

import (
	"os"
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
func hasFrontmatter(data string) bool {
	return strings.HasPrefix(strings.TrimLeft(data, "\n"), "---")
}

// hasFrontmatterTag reports whether the file content has the given tag in its
// frontmatter. Works even when the frontmatter closing --- is missing (Obsidian
// Web Clipper sometimes omits it). Scans at most the first 4000 bytes.
func hasFrontmatterTag(content, tag string) bool {
	content = strings.TrimLeft(content, "\n")
	if !strings.HasPrefix(content, "---") {
		return false
	}
	// Find closing ---; if absent, scan up to 4000 bytes of the file head.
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

// MarkAsProcessed adds tags: ["processed"] to a file's front matter.
// If the file has no front matter, a minimal block is prepended.
func MarkAsProcessed(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(data)
	if !hasFrontmatter(content) {
		content = "---\ntags: [\"processed\"]\n---\n" + content
	} else {
		content = replaceFrontmatterTags(content, []string{"processed"})
	}
	return os.WriteFile(path, []byte(content), 0644)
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
