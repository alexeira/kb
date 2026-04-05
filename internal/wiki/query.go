package wiki

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/alexeira/kb/internal/llm"
)

// QueryResult holds the LLM answer and the source files that informed it.
type QueryResult struct {
	Answer    string
	Sources   []string
	OutputFile string // non-empty when --out was used
}

// Query answers a question against the wiki using the index to locate relevant
// articles, then calls the provider with those articles as context.
// It is called by both `kb query` (CLI) and the kb_query MCP tool.
//
// When w is non-nil, the LLM response is streamed to w as it arrives.
// When outputFormat is "md" or "marp" and outFile is empty, the result is
// automatically saved to outputs/<slug>.<ext> inside the vault.
func Query(vaultPath, question string, outputFormat string, outFile string, provider llm.Provider, model string, w io.Writer) (QueryResult, error) {
	if question == "" {
		return QueryResult{}, fmt.Errorf("question cannot be empty")
	}

	index, err := ReadIndex(vaultPath)
	if err != nil {
		return QueryResult{}, err
	}

	// Use rg to find articles most likely relevant to the question.
	relevant, err := findRelevantFiles(vaultPath, question)
	if err != nil || len(relevant) == 0 {
		// Fallback: pass all wiki files (viable at ~100 articles).
		relevant = allWikiFiles(vaultPath)
	}

	prompt := buildQueryPrompt(vaultPath, question, index, outputFormat)

	// Auto-derive output path when a structured format is requested.
	if outFile == "" && outputFormat != "" && outputFormat != "text" {
		outFile = outputsPath(vaultPath, question, outputFormat)
	}

	opts := llm.RunOptions{
		Model:   model,
		Files:   relevant,
		OutFile: outFile,
		Writer:  w,
	}

	resp, err := provider.Run(prompt, opts)
	if err != nil {
		return QueryResult{}, fmt.Errorf("LLM query failed: %w", err)
	}

	return QueryResult{
		Answer:     resp.Text,
		Sources:    relevant,
		OutputFile: outFile,
	}, nil
}

// outputsPath returns the auto-generated path for a query result inside outputs/.
func outputsPath(vaultPath, question, format string) string {
	ext := ".md"
	if format == "marp" {
		ext = ".marp.md"
	}
	slug := questionSlug(question)
	dir := filepath.Join(vaultPath, "outputs")
	os.MkdirAll(dir, 0755) //nolint:errcheck
	return filepath.Join(dir, slug+ext)
}

// questionSlug converts a question into a filename-safe slug (max 48 chars).
func questionSlug(q string) string {
	q = strings.ToLower(q)
	var b strings.Builder
	for _, r := range q {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
			if b.Len() > 0 {
				b.WriteByte('-')
			}
		}
		if b.Len() >= 48 {
			break
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// findRelevantFiles searches wiki/ for files mentioning terms from question using rg.
func findRelevantFiles(vaultPath, question string) ([]string, error) {
	wikiDir := filepath.Join(vaultPath, "wiki")

	// Build a simple OR pattern from the first few significant words.
	words := significantWords(question, 5)
	if len(words) == 0 {
		return nil, fmt.Errorf("no significant terms in question")
	}
	pattern := strings.Join(words, "|")

	out, err := exec.Command("rg", "--files-with-matches", "--ignore-case", pattern, wikiDir).Output()
	if err != nil {
		return nil, err
	}

	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

// significantWords returns up to n words longer than 3 chars (filters out stop words).
func significantWords(s string, n int) []string {
	stopWords := map[string]bool{
		"what": true, "when": true, "where": true, "which": true, "who": true,
		"how": true, "why": true, "does": true, "have": true, "that": true,
		"this": true, "with": true, "from": true, "they": true, "their": true,
		"there": true, "about": true, "into": true, "more": true, "than": true,
	}
	var words []string
	for _, w := range strings.Fields(strings.ToLower(s)) {
		w = strings.Trim(w, "?.,!;:")
		if len(w) > 3 && !stopWords[w] {
			words = append(words, w)
			if len(words) >= n {
				break
			}
		}
	}
	return words
}

// allWikiFiles returns all .md files in wiki/ (excluding _index.md).
func allWikiFiles(vaultPath string) []string {
	wikiDir := filepath.Join(vaultPath, "wiki")
	out, err := exec.Command("fd", "--extension", "md", ".", wikiDir, "--exclude", "_index.md").Output()
	if err != nil {
		out, _ = exec.Command("find", wikiDir, "-name", "*.md", "-not", "-name", "_index.md").Output()
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files
}

// buildQueryPrompt loads the query workflow template from query-workflow.md in
// the vault root (falling back to the built-in default) and substitutes
// runtime values for {{question}}, {{index}}, and {{format_instructions}}.
func buildQueryPrompt(vaultPath, question, index, outputFormat string) string {
	tmpl := loadWorkflow(vaultPath, "query-workflow.md", defaultQueryWorkflow)

	formatInstr, ok := queryFormatInstructions[outputFormat]
	if !ok {
		formatInstr = "Answer in plain text, concise and direct."
	}

	tmpl = strings.ReplaceAll(tmpl, "{{question}}", question)
	tmpl = strings.ReplaceAll(tmpl, "{{index}}", index)
	tmpl = strings.ReplaceAll(tmpl, "{{format_instructions}}", formatInstr)
	return tmpl
}

// Ingest copies a file or downloads a URL into raw/.
// Called by both `kb ingest` and the kb_ingest MCP tool.
func Ingest(vaultPath, source string) (destPath string, imagesDownloaded int, err error) {
	rawDir := filepath.Join(vaultPath, "raw")
	if err = os.MkdirAll(rawDir, 0755); err != nil {
		return "", 0, fmt.Errorf("creating raw/: %w", err)
	}

	if isURL(source) {
		return ingestURL(vaultPath, source)
	}
	return ingestFile(rawDir, source)
}

func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func ingestFile(rawDir, src string) (string, int, error) {
	info, err := os.Stat(src)
	if err != nil {
		return "", 0, fmt.Errorf("source file not found: %s\nCheck the path and try again", src)
	}
	if info.IsDir() {
		return "", 0, fmt.Errorf("%s is a directory: provide a file path, not a directory", src)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", 0, fmt.Errorf("reading %s: %w", src, err)
	}
	dest := filepath.Join(rawDir, filepath.Base(src))
	if err := os.WriteFile(dest, data, 0644); err != nil {
		return "", 0, fmt.Errorf("writing to raw/%s: %w", filepath.Base(src), err)
	}
	return dest, 0, nil
}

func ingestURL(vaultPath, url string) (string, int, error) {
	// Use curl to fetch the URL content. wget fallback not implemented — curl
	// is present on all target platforms (macOS, Linux).
	_, err := exec.LookPath("curl")
	if err != nil {
		return "", 0, fmt.Errorf("curl not found in $PATH: install curl and try again")
	}

	// Derive a filename from the URL.
	urlPath := strings.TrimRight(url, "/")
	parts := strings.Split(urlPath, "/")
	filename := parts[len(parts)-1]
	if !strings.Contains(filename, ".") {
		filename += ".html"
	}
	if filename == "" {
		filename = "ingested.html"
	}

	rawDir := filepath.Join(vaultPath, "raw")
	dest := filepath.Join(rawDir, filename)

	out, err := exec.Command("curl", "-sL", url, "-o", dest).CombinedOutput()
	if err != nil {
		return "", 0, fmt.Errorf("downloading %s: %s\nCheck the URL and your network connection", url, strings.TrimSpace(string(out)))
	}

	return dest, 0, nil
}
