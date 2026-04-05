package wiki

import (
	"fmt"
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
func Query(vaultPath, question string, outputFormat string, outFile string, provider llm.Provider, model string) (QueryResult, error) {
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

	prompt := buildQueryPrompt(question, index, outputFormat)

	opts := llm.RunOptions{
		Model: model,
		Files: relevant,
	}
	if outFile != "" {
		opts.OutFile = outFile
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

// buildQueryPrompt constructs the prompt for a query, handling output format variants.
func buildQueryPrompt(question, index, outputFormat string) string {
	formatInstr := ""
	switch outputFormat {
	case "md":
		formatInstr = "Format your answer as clean Markdown with headings and bullet points."
	case "marp":
		formatInstr = "Format your answer as a Marp slide deck (--- slide separators, # for slide titles). Start with a title slide."
	default:
		formatInstr = "Answer in plain text, concise and direct."
	}

	return fmt.Sprintf(`You are a knowledge base assistant. Answer the question below using ONLY the provided wiki articles as your source.

Always cite the source filename (e.g. "Source: article-name.md") at the end of your answer.

%s

Question: %s

Current index for orientation:
%s`, formatInstr, question, index)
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
