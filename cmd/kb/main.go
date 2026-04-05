package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/alexeira/kb/internal/config"
	"github.com/alexeira/kb/internal/llm"
	internalmcp "github.com/alexeira/kb/internal/mcp"
	"github.com/alexeira/kb/internal/obsidian"
	"github.com/alexeira/kb/internal/tui"
	"github.com/alexeira/kb/internal/vault"
	"github.com/alexeira/kb/internal/wiki"
)

func main() {
	if err := rootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "kb",
		Short: "Personal Knowledge Base manager for Obsidian vaults",
		Long: `kb — a CLI and TUI for managing an LLM-powered personal knowledge base.

Run without arguments to open the interactive TUI dashboard.`,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			noTUI, _ := cmd.Flags().GetBool("no-tui")
			if noTUI {
				cmd.Help()
				return nil
			}
			return runTUI()
		},
	}

	root.PersistentFlags().Bool("no-tui", false, "disable TUI; print output to stdout for scripting")

	root.AddCommand(
		initCmd(),
		ingestCmd(),
		compileCmd(),
		queryCmd(),
		lintCmd(),
		syncCmd(),
		openCmd(),
		configCmd(),
		serveCmd(),
	)

	return root
}

// ---- kb init ----

func initCmd() *cobra.Command {
	var initGit bool

	cmd := &cobra.Command{
		Use:   "init [path]",
		Short: "Initialise a new kb vault",
		Long:  "Creates raw/, wiki/, outputs/, assets/ directories, writes the first wiki/_index.md, and optionally initialises git.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := config.DefaultVaultPath()
			if len(args) > 0 {
				path = args[0]
			}
			resolvedPath := vault.Resolve(path)
			if err := vault.Scaffold(resolvedPath); err != nil {
				return err
			}
			cfg, err := config.Load()
			if err != nil {
				cfg = config.Default()
			}
			cfg.Vault.Path = config.NormalizeVaultPath(path)
			if err := cfg.Save(); err != nil {
				return err
			}

			fmt.Printf("Vault initialised at %s\n", resolvedPath)
			fmt.Printf("Config updated: vault.path = %q\n", cfg.Vault.Path)

			gitRoot := vault.DetectGitRoot(resolvedPath)
			switch {
			case gitRoot != "":
				fmt.Printf("Using existing git repository at %s\n", gitRoot)
				fmt.Printf("`kb sync` will manage: %s\n", strings.Join(vault.ManagedPaths(), ", "))
			case initGit:
				if err := vault.InitGit(resolvedPath); err != nil {
					return fmt.Errorf("initialising git at %s: %w", resolvedPath, err)
				}
				fmt.Printf("Initialised git repository at %s\n", resolvedPath)
				printGitNextSteps(resolvedPath, false)
			default:
				fmt.Println("No git repository detected for this vault.")
				fmt.Println("`kb` will work locally, but `kb sync` will stay unavailable until git is set up.")
				printGitNextSteps(resolvedPath, true)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&initGit, "git", false, "initialise a git repository in the vault when no parent repository exists")
	return cmd
}

func printGitNextSteps(vaultPath string, includeInit bool) {
	fmt.Println("Next steps if you want remote sync:")
	if includeInit {
		fmt.Printf("  git -C %s init\n", vaultPath)
	}
	fmt.Printf("  git -C %s remote add origin <your-repo-url>\n", vaultPath)
	fmt.Printf("  git -C %s push -u origin main\n", vaultPath)
}

// ---- kb ingest ----

func ingestCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ingest <file|url>",
		Short: "Add a file or URL to raw/",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			vaultPath := vault.Resolve(cfg.Vault.Path)
			dest, images, err := wiki.Ingest(vaultPath, args[0])
			if err != nil {
				return err
			}
			fmt.Printf("Ingested: %s", dest)
			if images > 0 {
				fmt.Printf(" (%d images downloaded)", images)
			}
			fmt.Println()
			return nil
		},
	}
}

// ---- kb compile ----

func compileCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compile",
		Short: "Compile raw/ → wiki/ using the configured LLM",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			ensureProvider(cfg)

			model, _ := cmd.Flags().GetString("model")
			provider, err := buildProvider(cfg)
			if err != nil {
				return err
			}
			vaultPath := vault.Resolve(cfg.Vault.Path)

			result, err := wiki.Compile(vaultPath, provider, model, func(s string) {
				fmt.Println(s)
			})
			if err != nil {
				return err
			}
			fmt.Println(result.Summary())
			return nil
		},
	}
	cmd.Flags().String("model", "", "LLM model shorthand: haiku | sonnet | opus")
	return cmd
}

// ---- kb query ----

func queryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "query \"<question>\"",
		Short: "Ask a question against the wiki",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			ensureProvider(cfg)

			model, _ := cmd.Flags().GetString("model")
			outFormat, _ := cmd.Flags().GetString("out")
			outFile, _ := cmd.Flags().GetString("out-file")

			provider, err := buildProvider(cfg)
			if err != nil {
				return err
			}
			vaultPath := vault.Resolve(cfg.Vault.Path)

			result, err := wiki.Query(vaultPath, args[0], outFormat, outFile, provider, model)
			if err != nil {
				return err
			}

			if outFile != "" {
				fmt.Printf("Output written to %s\n", outFile)
			} else {
				fmt.Println(result.Answer)
			}
			return nil
		},
	}
	cmd.Flags().String("model", "", "LLM model shorthand")
	cmd.Flags().String("out", "text", "Output format: text | md | marp")
	cmd.Flags().String("out-file", "", "Write output to this file instead of stdout")
	return cmd
}

// ---- kb lint ----

func lintCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "lint",
		Short: "Check wiki for broken links, orphan notes, and quality issues",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			vaultPath := vault.Resolve(cfg.Vault.Path)
			result, err := wiki.Lint(vaultPath)
			if err != nil {
				return err
			}

			if len(result.Issues) == 0 {
				fmt.Println("No issues found. Your wiki looks healthy.")
				return nil
			}

			for _, iss := range result.Issues {
				fmt.Printf("[%s] %s: %s\n", iss.Type, iss.File, iss.Description)
			}
			fmt.Printf("\n%d issue(s) found\n", len(result.Issues))
			return nil
		},
	}
}

// ---- kb sync ----

func syncCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "sync [message]",
		Short: "Stage, commit, rebase, and push vault changes",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			message := ""
			if len(args) > 0 {
				message = args[0]
			}
			vaultPath := vault.Resolve(cfg.Vault.Path)
			result, err := vault.Sync(vaultPath, message)
			if err != nil {
				return err
			}
			if result.Pushed {
				fmt.Println("sync: committed and pushed")
			} else if result.Committed {
				fmt.Println("sync: committed (no remote or push failed)")
			} else {
				fmt.Println("sync: nothing to commit")
			}
			return nil
		},
	}
}

// ---- kb open ----

func openCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "open [subfolder]",
		Short: "Open the vault (or a subfolder) in Obsidian",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			vaultPath := vault.Resolve(cfg.Vault.Path)
			subfolder := ""
			if len(args) > 0 {
				subfolder = args[0]
			}
			return obsidian.Open(vaultPath, subfolder)
		},
	}
}

// ---- kb config ----

func configCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Show or edit ~/.config/kb/config.toml",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := config.Path()
			if err != nil {
				return err
			}
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			// Persist defaults on first run so the user has a file to edit.
			if _, statErr := os.Stat(p); os.IsNotExist(statErr) {
				if saveErr := cfg.Save(); saveErr != nil {
					return saveErr
				}
				fmt.Printf("Config file created: %s\n\n", p)
			} else {
				fmt.Printf("Config file: %s\n\n", p)
			}
			fmt.Printf("[vault]\npath = %q\n\n", cfg.Vault.Path)
			fmt.Printf("[provider]\ncli   = %q\nmodel = %q\n\n", cfg.Provider.CLI, cfg.Provider.Model)
			fmt.Printf("[git]\nauto_sync = %v\nremote    = %q\nbranch    = %q\n",
				cfg.Git.AutoSync, cfg.Git.Remote, cfg.Git.Branch)
			return nil
		},
	}
}

// ---- kb serve ----

func serveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Start the MCP server on stdio for Claude Code / OpenCode",
		RunE: func(cmd *cobra.Command, args []string) error {
			return internalmcp.Serve()
		},
	}
}

// ---- Helpers ----

// runTUI starts the Bubbletea TUI dashboard.
func runTUI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// If no provider is configured, enter the setup wizard.
	if cfg.Provider.CLI == "" {
		clis := llm.DetectCLIs()
		m := tui.NewModel(cfg)
		m.Screen = tui.ScreenSetupProvider
		m.DetectedCLIs = clis
		prog := tea.NewProgram(m, tea.WithAltScreen())
		_, err := prog.Run()
		return err
	}

	m := tui.NewModel(cfg)
	prog := tea.NewProgram(m, tea.WithAltScreen())
	_, err = prog.Run()
	return err
}

// buildProvider constructs an LLM provider from config.
func buildProvider(cfg *config.Config) (llm.Provider, error) {
	binary := cfg.Provider.CLI
	if binary == "" {
		return nil, fmt.Errorf("no LLM provider configured\nRun `kb` to open setup or set [provider].cli in `kb config`")
	}
	opts := llm.RuntimeOptions{}
	switch binary {
	case "claude":
		opts.ReasoningEffort = cfg.Reasoning.Claude.Effort
	case "codex":
		opts.ReasoningEffort = cfg.Reasoning.Codex.Effort
	case "opencode":
		opts.ReasoningEffort = cfg.Reasoning.OpenCode.Effort
	}
	return llm.NewCLIProvider(binary, cfg.Provider.Model, opts)
}

// ensureProvider opens the setup wizard if no provider is configured, then
// re-loads config. Since the wizard saves config to disk, we reload after it
// finishes. On headless (--no-tui) runs this is a no-op.
func ensureProvider(cfg *config.Config) {
	if cfg.Provider.CLI != "" {
		return
	}
	// Launch setup wizard in place of the command.
	clis := llm.DetectCLIs()
	m := tui.NewModel(cfg)
	m.Screen = tui.ScreenSetupProvider
	m.DetectedCLIs = clis
	prog := tea.NewProgram(m, tea.WithAltScreen())
	prog.Run()

	// Reload config that the wizard saved.
	if newCfg, err := config.Load(); err == nil {
		*cfg = *newCfg
	}
}
