package llm

import "testing"

func TestClaudeBuildArgsUsesEffortInsteadOfThinkingBudget(t *testing.T) {
	provider := &CLIProvider{
		Binary: "/usr/bin/claude",
		Model:  "sonnet",
		Opts: RuntimeOptions{
			ReasoningEffort: "high",
		},
	}

	args := provider.buildArgs("sonnet", "solve this")

	// Args now start with [-p --output-format json --no-session-persistence ...]
	modelIdx := -1
	for i, a := range args {
		if a == "--model" {
			modelIdx = i
			break
		}
	}
	if modelIdx < 0 || args[modelIdx+1] != "sonnet" {
		t.Fatalf("expected --model sonnet in args, got %v", args)
	}
	effortIdx := -1
	for i, a := range args {
		if a == "--effort" {
			effortIdx = i
			break
		}
	}
	if effortIdx < 0 || args[effortIdx+1] != "high" {
		t.Fatalf("expected --effort high in args, got %v", args)
	}
}

func TestClaudeBuildArgsSkipsEffortForHaiku(t *testing.T) {
	provider := &CLIProvider{
		Binary: "/usr/bin/claude",
		Model:  "haiku",
		Opts: RuntimeOptions{
			ReasoningEffort: "high",
		},
	}

	args := provider.buildArgs("haiku", "solve this")

	for i := range args {
		if args[i] == "--effort" {
			t.Fatalf("did not expect effort flag for haiku: %v", args)
		}
	}
}
