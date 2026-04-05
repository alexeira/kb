package llm

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CLIProvider delegates LLM calls to a local CLI binary (claude, opencode, codex).
type CLIProvider struct {
	// Binary is the name or path of the CLI binary to invoke.
	Binary string
	Model  string
	Opts   RuntimeOptions
}

// NewCLIProvider creates a CLIProvider for the given binary name.
// Returns an error if the binary is not found in $PATH.
func NewCLIProvider(binary, defaultModel string, opts RuntimeOptions) (*CLIProvider, error) {
	path, err := exec.LookPath(binary)
	if err != nil {
		return nil, fmt.Errorf(
			"LLM CLI %q not found in $PATH\n"+
				"Run `kb config` to switch providers, or install %s",
			binary, binary,
		)
	}
	return &CLIProvider{Binary: path, Model: defaultModel, Opts: opts}, nil
}

// NormalizeCLIName extracts the binary name from a display label produced by
// the TUI setup wizard (e.g. "Use Claude Code CLI..." → "claude").
func NormalizeCLIName(label string) string {
	switch {
	case strings.Contains(strings.ToLower(label), "claude"):
		return "claude"
	case strings.Contains(strings.ToLower(label), "opencode"):
		return "opencode"
	case strings.Contains(strings.ToLower(label), "codex"):
		return "codex"
	default:
		return label
	}
}

// DetectCLIs returns the names of supported CLI binaries found in $PATH.
func DetectCLIs() []string {
	candidates := []string{"claude", "opencode", "codex"}
	var found []string
	for _, name := range candidates {
		if _, err := exec.LookPath(name); err == nil {
			found = append(found, name)
		}
	}
	return found
}

// Run executes the LLM CLI with the given prompt and options.
// File contents are appended to the prompt before sending.
// When opts.Writer is set, output is streamed there and Response.Text is empty.
func (p *CLIProvider) Run(prompt string, opts RunOptions) (Response, error) {
	fullPrompt := prompt
	if len(opts.Files) > 0 {
		var sb strings.Builder
		sb.WriteString(prompt)
		sb.WriteString("\n\n---\n\n")
		for _, f := range opts.Files {
			content, err := readFile(f)
			if err != nil {
				return Response{}, fmt.Errorf("reading context file %s: %w", f, err)
			}
			fmt.Fprintf(&sb, "## File: %s\n\n%s\n\n", filepath.Base(f), content)
		}
		fullPrompt = sb.String()
	}

	model := opts.Model
	if model == "" {
		model = p.Model
	}

	if opts.Writer != nil {
		return p.runStreaming(model, fullPrompt, opts)
	}
	return p.runCapture(model, fullPrompt, opts)
}

// runCapture is the original blocking path: collect all output, parse, return.
func (p *CLIProvider) runCapture(model, fullPrompt string, opts RunOptions) (Response, error) {
	args := p.buildArgs(model, fullPrompt)
	cmd := exec.Command(p.Binary, args...)
	var stderrBuf strings.Builder
	cmd.Stderr = &stderrBuf
	cmd.Env = append([]string{}, os.Environ()...)

	out, err := cmd.Output()
	if err != nil {
		return Response{}, p.execError(err, stderrBuf.String())
	}

	resp := p.parseOutput(filepath.Base(p.Binary), out)

	if opts.OutFile != "" {
		if err := os.WriteFile(opts.OutFile, []byte(resp.Text), 0644); err != nil {
			return Response{}, fmt.Errorf("writing output to %s: %w", opts.OutFile, err)
		}
	}

	return resp, nil
}

// runStreaming pipes output to opts.Writer as it arrives.
// For claude: drops --output-format json so the CLI writes plain text to stdout.
// For opencode/codex: parses JSONL line-by-line and extracts text tokens.
// If opts.OutFile is set, output is tee'd to the file as well.
func (p *CLIProvider) runStreaming(model, fullPrompt string, opts RunOptions) (Response, error) {
	args := p.buildStreamArgs(model, fullPrompt)
	cmd := exec.Command(p.Binary, args...)
	var stderrBuf strings.Builder
	cmd.Stderr = &stderrBuf
	cmd.Env = append([]string{}, os.Environ()...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Response{}, fmt.Errorf("stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return Response{}, p.execError(err, stderrBuf.String())
	}

	dest := opts.Writer
	if opts.OutFile != "" {
		f, err := os.Create(opts.OutFile)
		if err != nil {
			return Response{}, fmt.Errorf("creating %s: %w", opts.OutFile, err)
		}
		defer f.Close()
		dest = io.MultiWriter(opts.Writer, f)
	}

	binaryName := filepath.Base(p.Binary)
	switch binaryName {
	case "opencode", "codex":
		p.streamJSONL(stdout, dest, binaryName)
	default:
		// claude and unknowns: plain text, pipe directly.
		io.Copy(dest, stdout) //nolint:errcheck
	}

	if err := cmd.Wait(); err != nil {
		return Response{}, p.execError(err, stderrBuf.String())
	}

	return Response{}, nil
}

// streamJSONL reads JSONL from r, extracts text tokens for the given provider,
// and writes them to w as they arrive.
func (p *CLIProvider) streamJSONL(r io.Reader, w io.Writer, binaryName string) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1<<20), 1<<20) // 1 MB per line
	for scanner.Scan() {
		line := scanner.Bytes()
		switch binaryName {
		case "codex":
			var event codexJSONLine
			if err := json.Unmarshal(line, &event); err != nil {
				continue
			}
			if event.Type == "item.completed" && event.Item != nil &&
				event.Item.Type == "agent_message" && event.Item.Text != "" {
				fmt.Fprint(w, event.Item.Text)
			}
		case "opencode":
			var event opencodeJSONLine
			if err := json.Unmarshal(line, &event); err != nil {
				continue
			}
			if event.Type == "text" && event.Part != nil && event.Part.Text != "" {
				fmt.Fprint(w, event.Part.Text)
			}
		}
	}
}

// execError builds a consistent error from a failed exec.Command.
func (p *CLIProvider) execError(err error, stderr string) error {
	name := filepath.Base(p.Binary)
	if hint := strings.TrimSpace(stderr); hint != "" {
		return fmt.Errorf("%s failed: %s", name, hint)
	}
	return fmt.Errorf("%s failed — check authentication (run `%s login` if needed)", name, name)
}

// claudeJSONOutput is the shape of `claude -p --output-format json`.
type claudeJSONOutput struct {
	Result string `json:"result"`
	Usage  struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
	TotalCostUSD float64 `json:"total_cost_usd"`
}

// codexJSONLine is one JSONL event from `codex exec --json`.
type codexJSONLine struct {
	Type string `json:"type"`
	Item *struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"item,omitempty"`
	Usage *struct {
		InputTokens       int `json:"input_tokens"`
		CachedInputTokens int `json:"cached_input_tokens"`
		OutputTokens      int `json:"output_tokens"`
	} `json:"usage,omitempty"`
}

// opencodeJSONLine is one JSONL event from `opencode run --format json`.
type opencodeJSONLine struct {
	Type string `json:"type"`
	Part *struct {
		Text   string  `json:"text,omitempty"`
		Cost   float64 `json:"cost,omitempty"`
		Tokens *struct {
			Input  int `json:"input"`
			Output int `json:"output"`
		} `json:"tokens,omitempty"`
	} `json:"part,omitempty"`
}

// parseOutput converts raw CLI stdout to a Response.
// For claude it decodes the JSON envelope; for codex/opencode it parses JSONL events.
// Other providers return plain text.
func (p *CLIProvider) parseOutput(binaryName string, raw []byte) Response {
	switch binaryName {
	case "claude":
		var j claudeJSONOutput
		if err := json.Unmarshal(raw, &j); err == nil && j.Result != "" {
			return Response{
				Text:         j.Result,
				InputTokens:  j.Usage.InputTokens,
				OutputTokens: j.Usage.OutputTokens,
				CostUSD:      j.TotalCostUSD,
			}
		}

	case "codex":
		var texts []string
		var resp Response
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if line == "" {
				continue
			}
			var event codexJSONLine
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				continue
			}
			switch event.Type {
			case "item.completed":
				if event.Item != nil && event.Item.Type == "agent_message" && event.Item.Text != "" {
					texts = append(texts, event.Item.Text)
				}
			case "turn.completed":
				if event.Usage != nil {
					resp.InputTokens = event.Usage.InputTokens + event.Usage.CachedInputTokens
					resp.OutputTokens = event.Usage.OutputTokens
				}
			}
		}
		resp.Text = strings.Join(texts, "\n")
		return resp

	case "opencode":
		var texts []string
		var resp Response
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if line == "" {
				continue
			}
			var event opencodeJSONLine
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				continue
			}
			switch event.Type {
			case "text":
				if event.Part != nil && event.Part.Text != "" {
					texts = append(texts, event.Part.Text)
				}
			case "step_finish":
				if event.Part != nil {
					if event.Part.Tokens != nil {
						resp.InputTokens = event.Part.Tokens.Input
						resp.OutputTokens = event.Part.Tokens.Output
					}
					resp.CostUSD = event.Part.Cost
				}
			}
		}
		resp.Text = strings.Join(texts, "")
		return resp
	}

	return Response{Text: strings.TrimSpace(string(raw))}
}

// buildStreamArgs is like buildArgs but omits structured output flags so that
// the CLI writes plain text (claude) or JSONL (opencode/codex) to stdout
// in real time rather than buffering a full JSON envelope.
func (p *CLIProvider) buildStreamArgs(model, prompt string) []string {
	binaryName := filepath.Base(p.Binary)
	switch binaryName {
	case "claude":
		// Drop --output-format json: claude then streams plain text to stdout.
		args := []string{"-p", "--no-session-persistence"}
		m := mapModelClaudeCLI(model)
		if m != "" {
			args = append(args, "--model", m)
		}
		if effort := p.claudeEffort(model); effort != "" {
			args = append(args, "--effort", effort)
		}
		args = append(args, prompt)
		return args
	default:
		// opencode and codex already emit JSONL line-by-line; same args as capture.
		return p.buildArgs(model, prompt)
	}
}

// buildArgs constructs the CLI argument list for the given binary.
// Model shorthands are mapped to provider-specific model IDs.
func (p *CLIProvider) buildArgs(model, prompt string) []string {
	binaryName := filepath.Base(p.Binary)

	switch binaryName {
	case "claude":
		// -p (--print): non-interactive mode required for piped use.
		// --output-format json: structured response with tokens + cost.
		// --no-session-persistence: don't save compile sessions to claude history.
		args := []string{"-p", "--output-format", "json", "--no-session-persistence"}
		m := mapModelClaudeCLI(model)
		if m != "" {
			args = append(args, "--model", m)
		}
		if effort := p.claudeEffort(model); effort != "" {
			args = append(args, "--effort", effort)
		}
		args = append(args, prompt)
		return args

	case "opencode":
		// --format json: JSONL output with text events and step_finish token usage.
		args := []string{"run", "--format", "json"}
		m := mapModelOpenCode(model)
		if m != "" {
			args = append(args, "--model", m)
		}
		if p.Opts.ReasoningEffort != "" {
			args = append(args, "--variant", p.Opts.ReasoningEffort)
		}
		args = append(args, prompt)
		return args

	case "codex":
		// "exec" is required for non-interactive (headless) mode.
		// "--json" produces JSONL output with structured events including token usage.
		args := []string{"exec", "--json"}
		if p.Opts.ReasoningEffort != "" {
			args = append(args, "-c", "model_reasoning_effort="+p.Opts.ReasoningEffort)
		}
		m := mapModelCodex(model)
		if m != "" {
			args = append(args, "--model", m)
		}
		args = append(args, prompt)
		return args

	default:
		return []string{prompt}
	}
}

func (p *CLIProvider) claudeEffort(model string) string {
	if !SupportsEffort("claude", model) {
		return ""
	}
	switch p.Opts.ReasoningEffort {
	case "low", "medium", "high":
		return p.Opts.ReasoningEffort
	case "max":
		if SupportsMaxEffort("claude", model) {
			return "max"
		}
	}
	return ""
}

// mapModelClaudeCLI maps Claude Code model IDs to CLI flags.
// Handles both legacy shorthand (haiku, sonnet, opus) and new IDs (default, opus-1m, etc).
func mapModelClaudeCLI(shorthand string) string {
	s := strings.ToLower(shorthand)
	switch s {
	// Legacy shorthands (for backwards compatibility)
	case "haiku":
		return "haiku"
	case "sonnet":
		return "sonnet"
	case "opus":
		return "opus"
	case "sonnet[1m]":
		return "sonnet[1m]"
	case "opus[1m]":
		return "opus[1m]"
	// New model IDs (from ListAvailableModels)
	case "default":
		return "sonnet"
	case "sonnet-1m":
		return "sonnet[1m]"
	case "opus-1m":
		return "opus[1m]"
	default:
		return s
	}
}

// mapModelOpenCode passes the model ID through unchanged.
// OpenCode expects provider/model format (e.g. "anthropic/claude-sonnet-4-6"),
// which is what the model list from getOpenCodeModels already stores.
func mapModelOpenCode(shorthand string) string {
	return shorthand
}

// mapModelCodex maps shorthands for the Codex CLI.
// Codex has its own model naming — pass IDs through unchanged.
func mapModelCodex(shorthand string) string {
	return shorthand
}

// readFile reads a file using bat --plain if available, falling back to os.ReadFile.
// Never shells out to cat per project rule 5.
func readFile(path string) (string, error) {
	if _, err := exec.LookPath("bat"); err == nil {
		out, err := exec.Command("bat", "--plain", "--color=never", path).Output()
		if err == nil {
			return string(out), nil
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
