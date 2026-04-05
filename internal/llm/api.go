package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// APIProvider calls LLM APIs directly via net/http (no SDK dependency).
// Supports Anthropic and OpenAI-compatible endpoints.
type APIProvider struct {
	provider string // "anthropic" | "openai"
	apiKey   string // plaintext (decrypted before construction)
	model    string // default model, overridden by RunOptions.Model
	opts     RuntimeOptions
}

// NewAPIProvider constructs an APIProvider with a plaintext (pre-decrypted) API key.
func NewAPIProvider(provider, apiKey, defaultModel string, opts RuntimeOptions) (*APIProvider, error) {
	if apiKey == "" {
		return nil, fmt.Errorf(
			"no API key configured for provider %q\n"+
				"Run `kb config` to enter your API key",
			provider,
		)
	}
	return &APIProvider{
		provider: provider,
		apiKey:   apiKey,
		model:    defaultModel,
		opts:     opts,
	}, nil
}

// Run sends prompt (plus any file contents) to the configured API and returns the response.
func (p *APIProvider) Run(prompt string, opts RunOptions) (Response, error) {
	fullPrompt, err := p.buildPrompt(prompt, opts.Files)
	if err != nil {
		return Response{}, err
	}

	model := p.resolveModel(opts.Model)

	var resp Response
	switch p.provider {
	case "anthropic":
		resp, err = p.callAnthropic(model, fullPrompt)
	case "openai":
		resp, err = p.callOpenAI(model, fullPrompt)
	default:
		return Response{}, fmt.Errorf("unknown API provider %q: run `kb config` to set provider to \"anthropic\" or \"openai\"", p.provider)
	}
	if err != nil {
		return Response{}, err
	}

	if opts.OutFile != "" {
		if writeErr := os.WriteFile(opts.OutFile, []byte(resp.Text), 0644); writeErr != nil {
			return Response{}, fmt.Errorf("writing output to %s: %w", opts.OutFile, writeErr)
		}
	}

	return resp, nil
}

// buildPrompt assembles the final prompt string, appending file contents as context.
func (p *APIProvider) buildPrompt(prompt string, files []string) (string, error) {
	if len(files) == 0 {
		return prompt, nil
	}
	var sb strings.Builder
	sb.WriteString(prompt)
	sb.WriteString("\n\n---\n\n")
	for _, f := range files {
		content, err := readFile(f)
		if err != nil {
			return "", fmt.Errorf("reading context file %s: %w", f, err)
		}
		fmt.Fprintf(&sb, "## File: %s\n\n%s\n\n", filepath.Base(f), content)
	}
	return sb.String(), nil
}

// resolveModel applies shorthand → full model ID mapping for the active provider.
func (p *APIProvider) resolveModel(shorthand string) string {
	if shorthand == "" {
		shorthand = p.model
	}
	switch p.provider {
	case "anthropic":
		return mapModelAnthropic(shorthand)
	case "openai":
		return mapModelOpenAI(shorthand)
	}
	return shorthand
}

// mapModelAnthropic maps shorthands to Anthropic API model IDs.
func mapModelAnthropic(shorthand string) string {
	switch strings.ToLower(shorthand) {
	case "haiku":
		return "claude-haiku-4-5-20251001"
	case "sonnet":
		return "claude-sonnet-4-6"
	case "opus":
		return "claude-opus-4-6"
	default:
		return shorthand
	}
}

// ---- Anthropic ----

type anthropicRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	Messages  []anthropicMessage `json:"messages"`
	Thinking  *anthropicThinking `json:"thinking,omitempty"`
}

type anthropicThinking struct {
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text,omitempty"`
	} `json:"content"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (p *APIProvider) callAnthropic(model, prompt string) (Response, error) {
	body := anthropicRequest{
		Model:     model,
		MaxTokens: 8192,
		Messages:  []anthropicMessage{{Role: "user", Content: prompt}},
	}
	if p.opts.ThinkingBudgetTokens > 0 {
		body.Thinking = &anthropicThinking{
			Type:         "enabled",
			BudgetTokens: p.opts.ThinkingBudgetTokens,
		}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return Response{}, fmt.Errorf("marshalling Anthropic request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(data))
	if err != nil {
		return Response{}, fmt.Errorf("creating Anthropic request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	httpResp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("calling Anthropic API: %w", err)
	}
	defer httpResp.Body.Close()

	raw, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return Response{}, fmt.Errorf("reading Anthropic response: %w", err)
	}

	var result anthropicResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return Response{}, fmt.Errorf("parsing Anthropic response (HTTP %d): %w", httpResp.StatusCode, err)
	}

	if result.Error != nil {
		return Response{}, fmt.Errorf("Anthropic API error (HTTP %d): %s\nCheck your API key with `kb config`", httpResp.StatusCode, result.Error.Message)
	}
	if len(result.Content) == 0 {
		return Response{}, fmt.Errorf("Anthropic API returned empty response (HTTP %d)", httpResp.StatusCode)
	}
	var out strings.Builder
	for _, block := range result.Content {
		if block.Text != "" {
			if out.Len() > 0 {
				out.WriteString("\n")
			}
			out.WriteString(block.Text)
		}
	}
	if out.Len() == 0 {
		return Response{}, fmt.Errorf("Anthropic API returned no text blocks (HTTP %d)", httpResp.StatusCode)
	}
	return Response{
		Text:         out.String(),
		InputTokens:  result.Usage.InputTokens,
		OutputTokens: result.Usage.OutputTokens,
	}, nil
}

// ---- OpenAI ----

type openAIRequest struct {
	Model           string          `json:"model"`
	Messages        []openAIMessage `json:"messages"`
	ReasoningEffort string          `json:"reasoning_effort,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (p *APIProvider) callOpenAI(model, prompt string) (Response, error) {
	body := openAIRequest{
		Model:    model,
		Messages: []openAIMessage{{Role: "user", Content: prompt}},
	}
	if p.opts.ReasoningEffort != "" {
		body.ReasoningEffort = p.opts.ReasoningEffort
	}
	data, err := json.Marshal(body)
	if err != nil {
		return Response{}, fmt.Errorf("marshalling OpenAI request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, "https://api.openai.com/v1/chat/completions", bytes.NewReader(data))
	if err != nil {
		return Response{}, fmt.Errorf("creating OpenAI request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	httpResp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("calling OpenAI API: %w", err)
	}
	defer httpResp.Body.Close()

	raw, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return Response{}, fmt.Errorf("reading OpenAI response: %w", err)
	}

	var result openAIResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return Response{}, fmt.Errorf("parsing OpenAI response (HTTP %d): %w", httpResp.StatusCode, err)
	}

	if result.Error != nil {
		return Response{}, fmt.Errorf("OpenAI API error (HTTP %d): %s\nCheck your API key with `kb config`", httpResp.StatusCode, result.Error.Message)
	}
	if len(result.Choices) == 0 {
		return Response{}, fmt.Errorf("OpenAI API returned empty response (HTTP %d)", httpResp.StatusCode)
	}

	return Response{
		Text:         result.Choices[0].Message.Content,
		InputTokens:  result.Usage.PromptTokens,
		OutputTokens: result.Usage.CompletionTokens,
	}, nil
}

// mapModelOpenAI maps shorthands to OpenAI model IDs.
func mapModelOpenAI(shorthand string) string {
	switch strings.ToLower(shorthand) {
	case "haiku":
		return "gpt-5-mini"
	case "sonnet":
		return "gpt-5"
	case "opus":
		return "gpt-5"
	default:
		return shorthand
	}
}
