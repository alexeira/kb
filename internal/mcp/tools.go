package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"

	"github.com/alexeira/kb/internal/llm"
	"github.com/alexeira/kb/internal/vault"
	"github.com/alexeira/kb/internal/wiki"
)

// registerTools registers all six MCP tools on the server.
// Each tool delegates entirely to the corresponding internal/ package function —
// no business logic lives here.
func registerTools(s *mcpgo.MCPServer, vaultPath string, provider llm.Provider) {
	s.AddTool(toolKBCompile(), handleCompile(vaultPath, provider))
	s.AddTool(toolKBQuery(), handleQuery(vaultPath, provider))
	s.AddTool(toolKBLint(), handleLint(vaultPath))
	s.AddTool(toolKBSync(), handleSync(vaultPath))
	s.AddTool(toolKBIngest(), handleIngest(vaultPath))
	s.AddTool(toolKBStatus(), handleStatus(vaultPath))
}

// ---- Tool definitions ----

func toolKBCompile() mcp.Tool {
	return mcp.NewTool("kb_compile",
		mcp.WithDescription("Compile raw source documents in the vault into wiki articles using the configured LLM."),
		mcp.WithString("model",
			mcp.Description("Model shorthand: haiku | sonnet | opus, or a full model ID. Optional."),
		),
	)
}

func toolKBQuery() mcp.Tool {
	return mcp.NewTool("kb_query",
		mcp.WithDescription("Answer a question against the wiki knowledge base."),
		mcp.WithString("question",
			mcp.Description("The question to answer."),
			mcp.Required(),
		),
		mcp.WithString("output_format",
			mcp.Description("Response format: text (default) | md | marp"),
		),
	)
}

func toolKBLint() mcp.Tool {
	return mcp.NewTool("kb_lint",
		mcp.WithDescription("Check the wiki for broken links, orphan notes, and LLM-detected quality issues."),
	)
}

func toolKBSync() mcp.Tool {
	return mcp.NewTool("kb_sync",
		mcp.WithDescription("Stage, commit, rebase, and push vault changes to the remote."),
		mcp.WithString("message",
			mcp.Description("Git commit message. Defaults to \"kb sync\"."),
		),
	)
}

func toolKBIngest() mcp.Tool {
	return mcp.NewTool("kb_ingest",
		mcp.WithDescription("Add a file or URL to raw/ for future compilation."),
		mcp.WithString("source",
			mcp.Description("Absolute file path or https:// URL to ingest."),
			mcp.Required(),
		),
	)
}

func toolKBStatus() mcp.Tool {
	return mcp.NewTool("kb_status",
		mcp.WithDescription("Return current vault statistics: wiki note count, unprocessed raw files, and uncommitted git changes."),
	)
}

// ---- Handlers ----

func handleCompile(vaultPath string, provider llm.Provider) mcpgo.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		model, _ := args["model"].(string)

		result, err := wiki.Compile(vaultPath, provider, model, nil)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		out, _ := json.Marshal(map[string]any{
			"notes_created": result.NotesCreated,
			"notes_updated": result.NotesUpdated,
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleQuery(vaultPath string, provider llm.Provider) mcpgo.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		question, _ := args["question"].(string)
		outputFormat, _ := args["output_format"].(string)

		if question == "" {
			return mcp.NewToolResultError("question is required"), nil
		}

		result, err := wiki.Query(vaultPath, question, outputFormat, "", provider, "", nil)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		out, _ := json.Marshal(map[string]any{
			"answer":  result.Answer,
			"sources": result.Sources,
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleLint(vaultPath string) mcpgo.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		result, err := wiki.Lint(vaultPath)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		type issueJSON struct {
			File        string `json:"file"`
			Type        string `json:"type"`
			Description string `json:"description"`
		}
		issues := make([]issueJSON, 0, len(result.Issues))
		for _, iss := range result.Issues {
			issues = append(issues, issueJSON{
				File:        iss.File,
				Type:        iss.Type,
				Description: iss.Description,
			})
		}

		out, _ := json.Marshal(map[string]any{"issues": issues})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleSync(vaultPath string) mcpgo.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		message, _ := args["message"].(string)

		result, err := vault.Sync(vaultPath, message)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		out, _ := json.Marshal(map[string]any{
			"committed": result.Committed,
			"pushed":    result.Pushed,
			"conflicts": result.Conflicts,
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleIngest(vaultPath string) mcpgo.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		source, _ := args["source"].(string)

		if source == "" {
			return mcp.NewToolResultError("source is required"), nil
		}

		dest, images, err := wiki.Ingest(vaultPath, source)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		out, _ := json.Marshal(map[string]any{
			"file":              dest,
			"images_downloaded": images,
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleStatus(vaultPath string) mcpgo.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		stats := vault.Gather(vaultPath, "", "")

		out, _ := json.Marshal(map[string]any{
			"wiki_count":          stats.WikiCount,
			"raw_unprocessed":     stats.RawUnprocessed,
			"uncommitted_changes": stats.UncommittedCount,
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

// textToolResult wraps a string as a plain-text MCP result (convenience alias).
func textToolResult(s string) *mcp.CallToolResult {
	return mcp.NewToolResultText(s)
}

// errorMsg formats an error for MCP tool error results.
func errorMsg(format string, args ...any) *mcp.CallToolResult {
	return mcp.NewToolResultError(fmt.Sprintf(format, args...))
}
