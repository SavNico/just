package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/SavNico/just/internal/completion"
	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/runner"
	"github.com/SavNico/just/internal/storage"
	"github.com/SavNico/just/internal/tui"
	"golang.org/x/term"
)

const version = "0.1.7"

func Run(args []string) int {
	if len(args) == 0 {
		return runSelection(tui.Run())
	}

	switch args[0] {
	case "-v", "--version":
		fmt.Printf("just version %s\n", version)
	case "--check-update", "--update":
		return runUpdate(args)
	case "-h", "--help":
		fmt.Println(tui.Help(terminalWidth()))
	case "-l", "--list":
		return listCommands()
	case "--history", "--favorites", "--recent":
		return listUsage(args[0])
	case "-s", "--search":
		return runSelection(tui.Search())
	case "-e", "--edit":
		if len(args) < 2 {
			fmt.Println("Error: please specify the command alias to edit.")
			fmt.Println("Usage: just -e <alias>")
			return 1
		}
		return editCommand(args[1])
	case "-d", "--delete":
		if len(args) < 2 {
			fmt.Println("Error: please specify the command alias to delete.")
			fmt.Println("Usage: just -d <alias>")
			return 1
		}
		return deleteCommand(args[1])
	case "__complete":
		_, cfg, err := loadConfig()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Print(completion.Aliases(cfg))
	case "--completion", "completion":
		if len(args) < 2 {
			fmt.Println("Error: please specify the target shell (powershell, zsh, bash, fish).")
			fmt.Println("Usage: just --completion <shell>")
			return 1
		}
		script, err := completion.Script(args[1])
		if err != nil {
			fmt.Println(err)
			return 1
		}
		fmt.Print(script)
	case "--install-completion", "install-completion":
		if err := completion.Install(); err != nil {
			fmt.Printf("Error getting home directory: %v\n", err)
			return 1
		}
	default:
		return executeCommand(args[0], args[1:])
	}
	return 0
}

func runSelection(title string, err error) int {
	if err != nil {
		fmt.Printf("Error starting TUI: %v\n", err)
		return 1
	}
	if title != "" {
		return executeCommand(title, nil)
	}
	return 0
}

func terminalWidth() int {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		w = 80
	}
	return w
}

func listCommands() int {
	w := terminalWidth()
	_, cfg, err := storage.LoadGlobal()
	if err != nil {
		fmt.Printf("Error formatting table: %v\n", err)
		return 1
	}
	fmt.Println(tui.RenderCommandsTable(cfg.SortedCommands(), -1, w))
	return 0
}

func loadConfig() (string, domain.Config, error) {
	path, err := storage.GlobalPath()
	if err != nil {
		return "", domain.Config{}, fmt.Errorf("Error getting config path: %w", err)
	}
	cfg, err := storage.Load(path)
	if err != nil {
		return "", domain.Config{}, fmt.Errorf("Error loading config: %w", err)
	}
	return path, cfg, nil
}

func lookupCommand(title string) (domain.Config, domain.CommandInfo, bool) {
	_, cfg, err := loadConfig()
	if err != nil {
		fmt.Println(err)
		return cfg, domain.CommandInfo{}, false
	}
	cmd, ok := cfg.Lookup(title)
	if !ok {
		fmt.Printf("Error: command '%s' not found.\n", title)
		fmt.Println("Run 'just -l' to see all available commands.")
	}
	return cfg, cmd, ok
}

func editCommand(title string) int {
	cfg, cmd, ok := lookupCommand(title)
	if !ok {
		return 1
	}
	saved, err := tui.Edit(cfg, cmd)
	if err != nil {
		fmt.Printf("Error running TUI: %v\n", err)
		return 1
	}
	if saved != "" {
		fmt.Printf("Command '%s' updated successfully.\n", saved)
	}
	return 0
}

func deleteCommand(title string) int {
	path, cfg, err := loadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if _, err := cfg.DeleteAlias(title, nil); err != nil {
		fmt.Printf("Error: %v.\n", err)
		return 1
	}
	if err := storage.Save(path, cfg); err != nil {
		fmt.Printf("Error saving config: %v\n", err)
		return 1
	}
	fmt.Printf("Command '%s' deleted successfully.\n", title)
	return 0
}

func executeCommand(title string, extraArgs []string) int {
	_, cmd, ok := lookupCommand(title)
	if !ok {
		return 1
	}
	runFile := os.Getenv("JUST_RUN_FILE")
	start := time.Now()
	code, err := runner.Run(cmd, extraArgs, runFile)
	if err != nil {
		fmt.Printf("Error %v\n", err)
		return code
	}
	run := domain.Execution{Alias: title, At: start.UTC(), Delegated: runFile != ""}
	if !run.Delegated {
		run.Result = &domain.Result{Duration: time.Since(start), ExitCode: code}
	}
	// Tracking is best effort: never change a command's streams or status.
	_ = storage.RecordRun(run)
	return code
}
