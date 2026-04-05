package llm

// RuntimeOptions carries provider-specific reasoning controls.
type RuntimeOptions struct {
	ReasoningEffort      string
	ThinkingBudgetTokens int
}
