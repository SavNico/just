package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

const version = "0.2.1"

func main() {
	cleanupOldExecutable()
	os.Exit(runCLI(os.Args[1:]))
}

func runCLI(args []string) int {
	// If no arguments, launch TUI
	if len(args) == 0 {
		return runTUISelection(initialModel())
	}

	// Handle special flags
	switch args[0] {
	case "-v", "--version":
		fmt.Printf("just version %s\n", version)
	case "--check-update", "--update":
		return runUpdateCLI(args)
	case "-h", "--help":
		printHelp()
	case "-l", "--list":
		return listCommands()
	case "-s", "--search":
		return searchCommands()
	case "--history", "--favorites", "--recent":
		return listUsage(args[0])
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
		completeAliases()
	case "--completion", "completion":
		if len(args) < 2 {
			fmt.Println("Error: please specify the target shell (powershell, zsh, bash, fish).")
			fmt.Println("Usage: just --completion <shell>")
			return 1
		}
		printCompletion(args[1])
	case "--install-completion", "install-completion":
		installCompletion()
	default:
		return executeCommand(args[0], args[1:])
	}
	return 0
}

func runTUISelection(m model) int {
	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Printf("Error starting TUI: %v\n", err)
		return 1
	}
	if fm, ok := finalModel.(model); ok && fm.commandToRun != "" {
		return executeCommand(fm.commandToRun, nil)
	}
	return 0
}

func searchCommands() int {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		fmt.Printf("Error getting config path: %v\n", err)
		return 1
	}
	cfg, err := loadConfig(globalPath)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		return 1
	}
	m := initialModel()
	m.fromCLI = true
	m.commands = cfg.SortedCommands()
	m.startSearch()
	return runTUISelection(m)
}

func listCommands() int {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		w = 80
	}
	tableStr, err := formatCommandsTable(-1, w)
	if err != nil {
		fmt.Printf("Error formatting table: %v\n", err)
		return 1
	}
	fmt.Println(tableStr)
	return 0
}

func editCommand(title string) int {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		fmt.Printf("Error getting config path: %v\n", err)
		return 1
	}

	cfg, err := loadConfig(globalPath)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		return 1
	}

	targetCmd, ok := cfg.Lookup(title)
	if !ok {
		fmt.Printf("Error: command '%s' not found.\n", title)
		fmt.Println("Run 'just -l' to see all available commands.")
		return 1
	}

	m := initialModel()
	m.fromCLI = true
	m.commands = cfg.SortedCommands()
	m, _ = m.startEditing(targetCmd)

	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Printf("Error running TUI: %v\n", err)
		return 1
	}

	if fm, ok := finalModel.(model); ok && fm.editSaved {
		fmt.Printf("Command '%s' updated successfully.\n", fm.editTitle)
	}
	return 0
}

func deleteCommand(title string) int {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		fmt.Printf("Error getting config path: %v\n", err)
		return 1
	}

	cfg, err := loadConfig(globalPath)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		return 1
	}

	if _, err := cfg.DeleteAlias(title, nil); err != nil {
		fmt.Printf("Error: %v.\n", err)
		return 1
	}

	if err := saveConfig(globalPath, cfg); err != nil {
		fmt.Printf("Error saving config: %v\n", err)
		return 1
	}

	fmt.Printf("Command '%s' deleted successfully.\n", title)
	return 0
}

func executeCommand(title string, extraArgs []string) int {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		fmt.Printf("Error getting config path: %v\n", err)
		return 1
	}
	cfg, err := loadConfig(globalPath)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		return 1
	}

	targetCmd, ok := cfg.Lookup(title)
	if !ok {
		fmt.Printf("Error: command '%s' not found.\n", title)
		fmt.Println("Run 'just -l' to see all available commands.")
		return 1
	}

	runFile := os.Getenv("JUST_RUN_FILE")
	start := time.Now()
	code, err := runSavedCommand(targetCmd, extraArgs, runFile)
	if err != nil {
		fmt.Printf("Error %v\n", err)
		return code
	}

	run := Execution{Alias: title, At: start.UTC(), Delegated: runFile != ""}
	if !run.Delegated {
		run.Result = &Result{Duration: time.Since(start), ExitCode: code}
	}
	// Tracking is best effort: never change a command's streams or status.
	_ = recordRun(run)
	return code
}

func listUsage(flag string) int {
	usage, err := loadUsage()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error loading usage:", err)
		return 1
	}
	if flag == "--history" {
		if len(usage.History) == 0 {
			fmt.Println("No entries yet.")
			return 0
		}
		fmt.Println("ALIAS\tTIME (UTC)\tDURATION\tEXIT")
		for _, run := range usage.History {
			fmt.Printf("%s\t%s\n", singleLine(run.Alias), formatRunDetails(run))
		}
		return 0
	}

	globalPath, err := getGlobalConfigPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cfg, err := loadConfig(globalPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	commands := slices.DeleteFunc(cfg.SortedCommands(), func(cmd CommandInfo) bool {
		stats := usage.ByAlias[cmd.Title]
		if flag == "--favorites" {
			return !stats.Favorite
		}
		return stats.Count == 0
	})
	if flag == "--recent" {
		slices.SortStableFunc(commands, func(a, b CommandInfo) int {
			return usage.ByAlias[b.Title].Last.At.Compare(usage.ByAlias[a.Title].Last.At)
		})
	}
	if len(commands) == 0 {
		fmt.Println("No entries yet.")
		return 0
	}
	fmt.Println("ALIAS\tRUNS\tLAST RUN (UTC)\tDURATION\tEXIT")
	for _, cmd := range commands {
		stats := usage.ByAlias[cmd.Title]
		fmt.Printf("%s\t%d\t%s\n", singleLine(cmd.Title), stats.Count, formatRunDetails(stats.Last))
	}
	return 0
}

func formatRunDetails(run Execution) string {
	if run.At.IsZero() {
		return "-\t-\t-"
	}
	at := run.At.UTC().Format(time.RFC3339Nano)
	if run.Delegated {
		return at + "\t-\tdelegated"
	}
	return fmt.Sprintf("%s\t%s\t%d", at, run.Result.Duration, run.Result.ExitCode)
}

func runUpdateCLI(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "Usage: just", args[0])
		return 1
	}
	install := args[0] == "--update"
	var (
		tag string
		err error
	)
	if install {
		tag, err = applyUpdate(version)
	} else {
		tag, err = checkUpdate(version)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	switch {
	case tag == "":
		fmt.Printf("just %s is up to date.\n", version)
	case install:
		fmt.Printf("Updated just from %s to %s.\n", version, tag)
	default:
		fmt.Printf("Update available: %s -> %s. Run just --update to install.\n", version, tag)
	}
	return 0
}

func printHelp() {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		w = 80
	}
	fmt.Println(lipgloss.NewStyle().MarginLeft(2).Render(getHelpContent(w)))
}

func renderUsageRow(cmd, arg string, availWidth int) string {
	cmdStr := cmdKeyStyle.Render(cmd)
	argWidth := availWidth - 7
	if argWidth < 10 {
		argWidth = 10
	}
	argStr := valStyle.Copy().Width(argWidth).Render(arg)
	return lipgloss.JoinHorizontal(lipgloss.Top, "  ", cmdStr, " ", argStr)
}

func renderOptionRow(opt, desc string, availWidth int) string {
	optStr := optKeyStyle.Render(opt)
	descWidth := availWidth - 25
	if descWidth < 10 {
		descWidth = 10
	}
	descStr := lipgloss.NewStyle().Foreground(white).Width(descWidth).Render(desc)
	return lipgloss.JoinHorizontal(lipgloss.Top, "  ", optStr, " ", descStr)
}

func getHelpBody(w int) string {
	availWidth := w - 4
	if availWidth < 30 {
		availWidth = 30
	}

	// Usage section (no leading top margin so it sits cleanly under the TUI divider)
	usageHeader := sectionHeaderStyle.Copy().MarginTop(0).Render("USAGE")
	usageContent := strings.Join([]string{
		renderUsageRow("just", "<command> [args...]", availWidth),
		renderUsageRow("just", "[options]", availWidth),
		renderUsageRow("just", "-l", availWidth),
		renderUsageRow("just", "-s", availWidth),
		renderUsageRow("just", "-e <alias>", availWidth),
		renderUsageRow("just", "-d <alias>", availWidth),
		renderUsageRow("just", "--completion <shell>", availWidth),
	}, "\n")

	// Options section
	optionsHeader := sectionHeaderStyle.Render("OPTIONS")
	optionsContent := strings.Join([]string{
		renderOptionRow("-h, --help", "Show this help menu", availWidth),
		renderOptionRow("-v, --version", "Show version information", availWidth),
		renderOptionRow("--check-update", "Check for a newer official release", availWidth),
		renderOptionRow("--update", "Replace this binary with a newer official release", availWidth),
		renderOptionRow("-l, --list", "List all registered commands in a table", availWidth),
		renderOptionRow("-s, --search", "Search saved commands interactively", availWidth),
		renderOptionRow("--history", "Show command execution history", availWidth),
		renderOptionRow("--favorites", "List favorite commands", availWidth),
		renderOptionRow("--recent", "List recently executed commands", availWidth),
		renderOptionRow("-e, --edit", "Edit a command by alias", availWidth),
		renderOptionRow("-d, --delete", "Delete a command by alias", availWidth),
		renderOptionRow("--completion <shell>", "Generate shell completion script (powershell, zsh, bash, fish)", availWidth),
	}, "\n")

	// App flow explanation
	infoTitle := lipgloss.NewStyle().Bold(true).Foreground(purple).Render("How it works:")
	infoBody := fmt.Sprintf(
		"1. Run %s to open the interactive TUI management panel.\n"+
			"2. Follow the prompt to name, configure, and save your command.\n"+
			"3. Run %s to see a table or %s to fuzzy search.\n"+
			"4. Execute them from anywhere by simply running %s.",
		lipgloss.NewStyle().Bold(true).Foreground(cyan).Render("just"),
		lipgloss.NewStyle().Bold(true).Foreground(cyan).Render("just -l"),
		lipgloss.NewStyle().Bold(true).Foreground(cyan).Render("just -s"),
		lipgloss.NewStyle().Bold(true).Foreground(cyan).Render("just <command>"),
	)

	contentWidth := availWidth - 6
	if contentWidth < 20 {
		contentWidth = 20
	}
	boxContent := lipgloss.JoinVertical(
		lipgloss.Left,
		infoTitle,
		"",
		lipgloss.NewStyle().MaxWidth(contentWidth).Render(infoBody),
	)
	infoBox := boxStyle.Copy().Render(boxContent)

	return lipgloss.JoinVertical(
		lipgloss.Left,
		usageHeader,
		usageContent,
		optionsHeader,
		optionsContent,
		infoBox,
	)
}

func getHelpContent(w int) string {
	availWidth := w - 4
	if availWidth < 30 {
		availWidth = 30
	}

	title := titleStyle.Render("JUST")
	subtitle := subtitleStyle.Copy().Width(availWidth).Render("A lightweight TUI-based command container & runner.")

	return lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		subtitle,
		"",
		getHelpBody(w),
	)
}
