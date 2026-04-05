package llm

import "io"

// Provider is the single interface for all LLM backends.
// Implementations must be safe for concurrent use.
type Provider interface {
	Run(prompt string, opts RunOptions) (Response, error)
}

// RunOptions configures a single LLM invocation.
type RunOptions struct {
	// Model accepts shorthands ("haiku", "sonnet", "opus") or full model IDs.
	// Mapped to provider-specific strings in each implementation.
	// Unknown values are passed through unchanged.
	Model string

	// Files is a list of file paths whose contents will be injected into the
	// prompt as additional context. The implementation decides the exact format.
	Files []string

	// OutFile, if non-empty, writes the LLM response to this path instead of
	// returning it inline. Used by `kb query --out`.
	OutFile string

	// Writer, if non-nil, streams the LLM output to this writer as it arrives
	// instead of buffering the full response. Response.Text will be empty.
	// If OutFile is also set, output is tee'd to both the writer and the file.
	Writer io.Writer
}

// Response holds the LLM output and optional usage metadata.
// Token counts and cost are zero when the provider does not expose them.
type Response struct {
	Text         string
	InputTokens  int
	OutputTokens int
	CostUSD      float64 // populated by claude --output-format json and API providers
}
