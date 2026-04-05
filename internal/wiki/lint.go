package wiki

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// LintIssue describes a single problem found in the wiki.
type LintIssue struct {
	File        string
	Type        string // "broken-link" | "orphan"
	Description string
}

// LintResult is the full output of a lint run.
type LintResult struct {
	Issues []LintIssue
}

// Summary returns a single-line summary suitable for TUI display.
func (r LintResult) Summary() string {
	if len(r.Issues) == 0 {
		return "lint: no issues found"
	}
	return fmt.Sprintf("lint: %d issue(s) found", len(r.Issues))
}

// Lint runs structural checks (broken links, orphans) against the wiki.
// Called by `kb lint`, the kb_lint MCP tool, and the TUI.
func Lint(vaultPath string) (LintResult, error) {
	articles, err := loadArticles(vaultPath)
	if err != nil {
		return LintResult{}, err
	}
	if len(articles) == 0 {
		return LintResult{}, fmt.Errorf("wiki/ is empty\nRun `kb compile` to generate wiki articles from raw/")
	}

	var issues []LintIssue
	issues = append(issues, checkBrokenLinks(articles)...)
	issues = append(issues, checkOrphans(vaultPath, articles)...)

	return LintResult{Issues: issues}, nil
}

// article holds a wiki file's path and parsed [[wikilinks]].
type article struct {
	path  string
	name  string // base name without extension
	links []string
}

// loadArticles reads all .md files from wiki/ (excluding _index.md).
func loadArticles(vaultPath string) ([]article, error) {
	wikiDir := filepath.Join(vaultPath, "wiki")
	out, err := exec.Command("fd", "--extension", "md", ".", wikiDir, "--exclude", "_index.md").Output()
	if err != nil {
		out, err = exec.Command("find", wikiDir, "-name", "*.md", "-not", "-name", "_index.md").Output()
		if err != nil {
			return nil, fmt.Errorf("listing wiki articles: %w", err)
		}
	}

	linkRe := regexp.MustCompile(`\[\[([^\]]+)\]\]`)
	var articles []article

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		data, readErr := os.ReadFile(line)
		if readErr != nil {
			continue
		}
		matches := linkRe.FindAllStringSubmatch(string(data), -1)
		var links []string
		for _, m := range matches {
			links = append(links, m[1])
		}
		name := strings.TrimSuffix(filepath.Base(line), ".md")
		articles = append(articles, article{path: line, name: name, links: links})
	}
	return articles, nil
}

// checkBrokenLinks finds [[wikilinks]] that do not correspond to any article.
func checkBrokenLinks(articles []article) []LintIssue {
	known := make(map[string]bool, len(articles))
	for _, a := range articles {
		known[a.name] = true
	}

	var issues []LintIssue
	for _, a := range articles {
		for _, link := range a.links {
			target := strings.SplitN(link, "|", 2)[0] // handle [[name|alias]]
			target = strings.TrimSuffix(target, ".md")
			if !known[target] {
				issues = append(issues, LintIssue{
					File:        filepath.Base(a.path),
					Type:        "broken-link",
					Description: fmt.Sprintf("[[%s]] does not match any wiki article", link),
				})
			}
		}
	}
	return issues
}

// checkOrphans finds articles that are not linked from any other article.
func checkOrphans(vaultPath string, articles []article) []LintIssue {
	linked := make(map[string]bool)
	for _, a := range articles {
		for _, link := range a.links {
			target := strings.SplitN(link, "|", 2)[0]
			target = strings.TrimSuffix(target, ".md")
			linked[target] = true
		}
	}

	// Also check _index.md for links.
	if index, err := ReadIndex(vaultPath); err == nil {
		linkRe := regexp.MustCompile(`\[\[([^\]]+)\]\]`)
		for _, m := range linkRe.FindAllStringSubmatch(index, -1) {
			target := strings.SplitN(m[1], "|", 2)[0]
			target = strings.TrimSuffix(target, ".md")
			linked[target] = true
		}
	}

	var issues []LintIssue
	for _, a := range articles {
		if !linked[a.name] {
			issues = append(issues, LintIssue{
				File:        filepath.Base(a.path),
				Type:        "orphan",
				Description: "article is not linked from any other wiki file or _index.md",
			})
		}
	}
	return issues
}
