package llm

import (
	"encoding/json"
	"os/exec"
	"strings"
)

// ModelInfo holds rich metadata about an LLM model.
type ModelInfo struct {
	ID               string   // "claude-sonnet-4-6", "gpt-5.4", "big-pickle"
	Name             string   // "Sonnet 4.6", "GPT-5.4"
	Description      string   // "Best for everyday tasks", "Latest frontier..."
	MaxContext       int      // 200000, 1050000, etc
	SupportsEffort   bool
	EffortOptions    []string // ["low", "medium", "high", "xhigh"]
	SupportsMaxEffort bool
}

// AvailableModels returns the recommended model choices for a given provider (deprecated).
// Uses the static fallback — never blocks.
func AvailableModels(provider string) []string {
	models := ListAvailableModelsFallback(provider)
	result := make([]string, len(models))
	for i, m := range models {
		result[i] = m.ID
	}
	return result
}

// ListAvailableModels returns detailed ModelInfo for each provider.
// For OpenCode, attempts to fetch dynamically via CLI; falls back to hardcoded list.
// NOTE: This may block for OpenCode. Use ListAvailableModelsFallback in UI hot paths.
func ListAvailableModels(provider string) []ModelInfo {
	switch strings.ToLower(provider) {
	case "opencode":
		return getOpenCodeModels()
	case "claude":
		return getClaudeCodeModels()
	case "codex":
		return getCodexModels()
	case "anthropic":
		return getClaudeCodeModels()
	default:
		return []ModelInfo{{ID: "default", Name: "Default"}}
	}
}

// ListAvailableModelsFallback returns the static list without calling any CLI.
// Safe to call from UI render loops — never blocks.
func ListAvailableModelsFallback(provider string) []ModelInfo {
	switch strings.ToLower(provider) {
	case "opencode":
		return openCodeFallbackModels()
	case "claude", "anthropic":
		return getClaudeCodeModels()
	case "codex":
		return getCodexModels()
	default:
		return []ModelInfo{{ID: "default", Name: "Default"}}
	}
}

// getOpenCodeModels fetches available models from opencode CLI.
// Falls back to hardcoded list if CLI unavailable.
func getOpenCodeModels() []ModelInfo {
	if models := fetchOpenCodeModelsDynamic(); len(models) > 0 {
		return models
	}
	return openCodeFallbackModels()
}

// openCodeFallbackModels returns known free OpenCode models without calling the CLI.
func openCodeFallbackModels() []ModelInfo {
	return []ModelInfo{
		{
			ID:             "opencode/big-pickle",
			Name:           "Big Pickle",
			Description:    "Free frontier agentic model · 200K context",
			MaxContext:     200000,
			SupportsEffort: false,
		},
		{
			ID:             "opencode/gpt-5-nano",
			Name:           "GPT-5 Nano",
			Description:    "Free OpenAI model · 400K context",
			MaxContext:     400000,
			SupportsEffort: true,
			EffortOptions:  []string{"minimal", "low", "medium", "high"},
		},
		{
			ID:             "opencode/qwen3.6-plus-free",
			Name:           "Qwen 3.6 Plus Free",
			Description:    "Free Qwen model · 1M+ context",
			MaxContext:     1048576,
			SupportsEffort: true,
			EffortOptions:  []string{"low", "medium", "high"},
		},
	}
}

// fetchOpenCodeModelsDynamic calls `opencode models --verbose` and parses JSON.
func fetchOpenCodeModelsDynamic() []ModelInfo {
	cmd := exec.Command("opencode", "models", "--verbose")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	var result []ModelInfo
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}

		// Collect full JSON object (may span multiple lines)
		var jsonLines []string
		jsonLines = append(jsonLines, line)
		bracketCount := strings.Count(line, "{") - strings.Count(line, "}")

		for bracketCount > 0 && i+1 < len(lines) {
			i++
			nextLine := strings.TrimSpace(lines[i])
			jsonLines = append(jsonLines, nextLine)
			bracketCount += strings.Count(nextLine, "{") - strings.Count(nextLine, "}")
		}

		jsonStr := strings.Join(jsonLines, "\n")
		model := parseOpenCodeModel(jsonStr)
		if model != nil {
			result = append(result, *model)
		}
	}

	return result
}

// parseOpenCodeModel extracts ModelInfo from a JSON model object.
func parseOpenCodeModel(jsonStr string) *ModelInfo {
	var raw struct {
		ID         string `json:"id"`
		ProviderID string `json:"providerID"`
		Name       string `json:"name"`
		Limit      struct {
			Context int `json:"context"`
		} `json:"limit"`
		Variants map[string]interface{} `json:"variants"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &raw); err != nil {
		return nil
	}

	if raw.ID == "" {
		return nil
	}

	// OpenCode CLI expects --model provider/model format.
	fullID := raw.ID
	if raw.ProviderID != "" {
		fullID = raw.ProviderID + "/" + raw.ID
	}

	model := &ModelInfo{
		ID:         fullID,
		Name:       raw.Name,
		MaxContext: raw.Limit.Context,
	}

	// Extract effort options from variants
	if len(raw.Variants) > 0 {
		model.SupportsEffort = true
		for effort := range raw.Variants {
			model.EffortOptions = append(model.EffortOptions, effort)
		}
	}

	return model
}

// getClaudeCodeModels returns hardcoded Claude Code models (as of 2026-04, Pro plan).
// Effort verified on Pro plan — Max plan may expose additional options.
func getClaudeCodeModels() []ModelInfo {
	return []ModelInfo{
		{
			ID:             "default",
			Name:           "Default (recommended)",
			Description:    "Sonnet 4.6 · Best for everyday tasks",
			MaxContext:     200000,
			SupportsEffort: true,
			EffortOptions:  []string{"low", "medium", "high"},
		},
		{
			ID:             "sonnet-1m",
			Name:           "Sonnet (1M context)",
			Description:    "Sonnet 4.6 with 1M context · Billed as extra usage · $3/$15 per Mtok",
			MaxContext:     1000000,
			SupportsEffort: true,
			EffortOptions:  []string{"low", "medium", "high"},
		},
		{
			ID:                "opus",
			Name:              "Opus",
			Description:       "Opus 4.6 · Most capable for complex work · ~2× usage vs Sonnet",
			MaxContext:        200000,
			SupportsEffort:    true,
			EffortOptions:     []string{"low", "medium", "high", "max"},
			SupportsMaxEffort: true,
		},
		{
			ID:                "opus-1m",
			Name:              "Opus (1M context)",
			Description:       "Opus 4.6 with 1M context · ~2× usage vs Sonnet · Billed as extra usage · $5/$25 per Mtok",
			MaxContext:        1000000,
			SupportsEffort:    true,
			EffortOptions:     []string{"low", "medium", "high", "max"},
			SupportsMaxEffort: true,
		},
		{
			ID:             "haiku",
			Name:           "Haiku",
			Description:    "Haiku 4.5 · Fastest for quick answers",
			MaxContext:     200000,
			SupportsEffort: false,
		},
	}
}

// getCodexModels returns hardcoded Codex models (as of 2026-04).
func getCodexModels() []ModelInfo {
	return []ModelInfo{
		{
			ID:                "gpt-5.4",
			Name:              "GPT-5.4",
			Description:       "Latest frontier agentic coding model.",
			MaxContext:        1050000,
			SupportsEffort:    true,
			EffortOptions:     []string{"none", "low", "medium", "high", "xhigh"},
			SupportsMaxEffort: true,
		},
		{
			ID:             "gpt-5.4-mini",
			Name:           "GPT-5.4 mini",
			Description:    "Smaller frontier agentic coding model.",
			MaxContext:     400000,
			SupportsEffort: true,
			EffortOptions:  []string{"none", "low", "medium", "high", "xhigh"},
		},
		{
			ID:             "gpt-5.3-codex",
			Name:           "GPT-5.3 Codex",
			Description:    "Frontier Codex-optimized agentic coding model.",
			MaxContext:     400000,
			SupportsEffort: true,
			EffortOptions:  []string{"low", "medium", "high", "xhigh"},
		},
		{
			ID:             "gpt-5.2-codex",
			Name:           "GPT-5.2 Codex",
			Description:    "Frontier agentic coding model.",
			MaxContext:     400000,
			SupportsEffort: true,
			EffortOptions:  []string{"low", "medium", "high", "xhigh"},
		},
		{
			ID:             "gpt-5.2",
			Name:           "GPT-5.2",
			Description:    "Optimized for professional work and long-running agents.",
			MaxContext:     400000,
			SupportsEffort: true,
			EffortOptions:  []string{"none", "low", "medium", "high", "xhigh"},
		},
		{
			ID:             "gpt-5.1-codex-max",
			Name:           "GPT-5.1 Codex Max",
			Description:    "Codex-optimized model for deep and fast reasoning.",
			MaxContext:     400000,
			SupportsEffort: true,
			EffortOptions:  []string{"low", "medium", "high"},
		},
	}
}

// SupportsEffort reports whether the provider/model pair exposes effort control.
// Uses the static fallback — never blocks.
func SupportsEffort(provider, model string) bool {
	models := ListAvailableModelsFallback(provider)
	model = strings.ToLower(strings.TrimSpace(model))
	model = normalizeClaudeModel(provider, model)

	for _, m := range models {
		if strings.ToLower(m.ID) == model {
			return m.SupportsEffort
		}
	}
	return false
}

// normalizeClaudeModel maps legacy Claude shorthands to current model IDs.
func normalizeClaudeModel(provider, model string) string {
	if strings.ToLower(provider) != "claude" {
		return model
	}

	switch model {
	case "sonnet":
		return "default"
	case "sonnet[1m]":
		return "sonnet-1m"
	case "opus[1m]":
		return "opus-1m"
	default:
		return model
	}
}

// EffortOptions returns the valid effort choices for the provider/model pair.
// Uses the static fallback — never blocks.
func EffortOptions(provider, model string) []string {
	models := ListAvailableModelsFallback(provider)
	model = strings.ToLower(strings.TrimSpace(model))
	model = normalizeClaudeModel(provider, model)

	for _, m := range models {
		if strings.ToLower(m.ID) == model {
			return m.EffortOptions
		}
	}
	return nil
}

// SupportsMaxEffort returns whether a model supports max-level reasoning.
// Uses the static fallback — never blocks.
func SupportsMaxEffort(provider, model string) bool {
	models := ListAvailableModelsFallback(provider)
	model = strings.ToLower(strings.TrimSpace(model))
	model = normalizeClaudeModel(provider, model)

	for _, m := range models {
		if strings.ToLower(m.ID) == model {
			return m.SupportsMaxEffort
		}
	}
	return false
}

// DefaultModel returns the default model ID for a provider.
func DefaultModel(provider string) string {
	models := ListAvailableModels(provider)
	if len(models) > 0 {
		return models[0].ID
	}
	return "default"
}
