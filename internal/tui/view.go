package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	// Colors
	purple = lipgloss.Color("99")  // Vibrant Purple
	gray   = lipgloss.Color("244") // Mid Gray for explanations
	cyan   = lipgloss.Color("86")  // Aqua/Cyan for emphasis
	white  = lipgloss.Color("255") // Pure White

	// CLI Help Styles
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(white).
			Background(purple).
			Padding(0, 1).
			MarginBottom(1)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(gray).
			Italic(true).
			MarginBottom(1)

	sectionHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(purple).
				MarginTop(1).
				MarginBottom(0)

	cmdKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cyan)

	optKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cyan).
			Width(22)

	valStyle = lipgloss.NewStyle().
			Foreground(white)

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(purple).
			Padding(0, 2).
			MarginTop(1).
			MarginBottom(0)

	footerStyle = lipgloss.NewStyle().
			Foreground(gray).
			MarginTop(1)
)

func (m model) View() string {
	if m.state == stateSearch && m.err == nil {
		return m.searchView()
	}
	helpText := getHelpContent(m.width)

	var content string
	var footer string
	footerStyleCopy := footerStyle.Copy().Width(m.width - 4)

	if m.err != nil {
		content = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true).Width(m.width - 4).Render(fmt.Sprintf("Error: %v", m.err))
		if m.fromCLI {
			footer = footerStyleCopy.Render("Press Esc to exit.")
		} else {
			footer = footerStyleCopy.Render("Press Esc to return to menu.")
		}
	} else {
		switch m.state {
		case stateMenu:
			var lines []string
			lines = append(lines, sectionHeaderStyle.Render("MENU SELECTION:"))
			for i, choice := range m.choices {
				if i == m.cursor {
					lines = append(lines, lipgloss.NewStyle().Foreground(cyan).Bold(true).Render(fmt.Sprintf("  ❯ %s", choice)))
				} else {
					lines = append(lines, lipgloss.NewStyle().Foreground(gray).Render(fmt.Sprintf("    %s", choice)))
				}
			}
			content = strings.Join(lines, "\n")
			footer = footerStyleCopy.Render("Use ↑/↓ or j/k to navigate. Press Enter to select.")

		case stateList:
			header, action := "REGISTERED COMMANDS", "Enter run · e edit · d/x delete"
			switch m.listMode {
			case modeDelete:
				header, action = "DELETE COMMAND", "Enter/d/x delete"
			case modeEdit:
				header, action = "EDIT COMMAND", "Enter/e edit · d/x delete"
			}
			content = lipgloss.JoinVertical(lipgloss.Left,
				sectionHeaderStyle.Render(header),
				RenderCommandsTable(m.commands, m.listCursor, m.width),
			)
			if m.lastDelete != nil {
				action += " · u undo"
			}
			footer = footerStyleCopy.Render("↑/↓ j/k move · " + action + " · Esc/q back")

		case stateConfirmDelete:
			content = sectionHeaderStyle.Copy().Width(m.width - 4).Render(fmt.Sprintf("Delete %q?", m.commands[m.listCursor].Title))
			footer = footerStyleCopy.Render("y confirm · n/Esc cancel")

		case stateAddSaveLocation:
			var lines []string
			lines = append(lines, sectionHeaderStyle.Render("ADD NEW COMMAND: EXECUTION LOCATION"))
			lines = append(lines, "Where do you want to run this command context from?")

			options := []string{"Current Directory (pwd)", "Write Manually (specify path)", "No Path (runs where 'just' is executed)"}
			for i, opt := range options {
				if i == m.saveLocCursor {
					lines = append(lines, lipgloss.NewStyle().Foreground(cyan).Bold(true).Render(fmt.Sprintf("  ❯ %s", opt)))
				} else {
					lines = append(lines, lipgloss.NewStyle().Foreground(gray).Render(fmt.Sprintf("    %s", opt)))
				}
			}
			content = strings.Join(lines, "\n")
			footer = footerStyleCopy.Render("Use ↑/↓ to choose. Enter to confirm. Esc to cancel.")

		case stateAddPathInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				sectionHeaderStyle.Render("ADD NEW COMMAND: DIRECTORY PATH"),
				"Enter the directory path where this command should run (e.g. ~/Desktop):",
				m.textInput.View(),
			)
			footer = footerStyleCopy.Render("Enter to confirm. Esc to go back.")

		case stateAddCommandInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				sectionHeaderStyle.Render("ADD NEW COMMAND: ENTER COMMAND"),
				"Type the command you want to add to your container:",
				m.textInput.View(),
			)
			footer = footerStyleCopy.Render("Enter to confirm. Esc to go back.")

		case stateAddTitleInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				sectionHeaderStyle.Render("ADD NEW COMMAND: ENTER ALIAS"),
				"Type an alias for this command (no spaces allowed):",
				m.textInput.View(),
			)
			footer = footerStyleCopy.Render("Enter to confirm. Esc to go back.")

		case stateAddDescInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				sectionHeaderStyle.Render("ADD NEW COMMAND: ENTER DESCRIPTION"),
				"Type a short description of what this command does:",
				m.textInput.View(),
			)
			footer = footerStyleCopy.Render("Enter to save. Esc to go back.")

		case stateEditDirectoryInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				sectionHeaderStyle.Render("EDIT COMMAND: DIRECTORY PATH"),
				"Enter directory path where this command should run (leave empty for none):",
				m.textInput.View(),
			)
			footer = footerStyleCopy.Render("Enter to confirm. Esc to cancel.")

		case stateEditCommandInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				sectionHeaderStyle.Render("EDIT COMMAND: ENTER COMMAND"),
				"Edit the command to execute:",
				m.textInput.View(),
			)
			footer = footerStyleCopy.Render("Enter to confirm. Esc to go back.")

		case stateEditTitleInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				sectionHeaderStyle.Render("EDIT COMMAND: ENTER ALIAS"),
				"Edit alias for this command (no spaces allowed):",
				m.textInput.View(),
			)
			footer = footerStyleCopy.Render("Enter to confirm. Esc to go back.")

		case stateEditDescInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				sectionHeaderStyle.Render("EDIT COMMAND: ENTER DESCRIPTION"),
				"Edit description of what this command does:",
				m.textInput.View(),
			)
			footer = footerStyleCopy.Render("Enter to save. Esc to go back.")
		}
	}

	tuiOutput := lipgloss.JoinVertical(
		lipgloss.Left,
		helpText,
		content,
		footer,
	)

	return lipgloss.NewStyle().MarginLeft(2).Render(tuiOutput)
}

func Help(width int) string {
	return lipgloss.NewStyle().MarginLeft(2).Render(getHelpContent(width))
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

func getHelpContent(w int) string {
	availWidth := w - 4
	if availWidth < 30 {
		availWidth = 30
	}

	// Banner/Header
	title := titleStyle.Render("JUST")
	subtitle := subtitleStyle.Copy().Width(availWidth).Render("A lightweight TUI-based command container & runner.")

	// Usage section
	usageHeader := sectionHeaderStyle.Render("USAGE")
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
		renderOptionRow("--history", "Show command execution history, newest first", availWidth),
		renderOptionRow("--recent", "List recently run commands with counts", availWidth),
		renderOptionRow("--favorites", "List favorites (Ctrl+F in search to toggle)", availWidth),
		renderOptionRow("-e, --edit", "Edit a command by alias", availWidth),
		renderOptionRow("-d, --delete", "Delete a command by alias", availWidth),
		renderOptionRow("--completion <shell>", "Generate shell completion script (powershell, zsh, bash, fish)", availWidth),
	}, "\n")

	// App flow explanation
	infoTitle := lipgloss.NewStyle().Bold(true).Foreground(purple).Render("How it works:")
	infoBody := fmt.Sprintf(
		"1. Run %s to open the interactive TUI management panel.\n"+
			"2. Follow the prompt to name, configure, and save your command.\n"+
			"3. Run %s to see a table of your saved commands.\n"+
			"4. Run %s. Extra arguments are passed literally.",
		lipgloss.NewStyle().Bold(true).Foreground(cyan).Render("just"),
		lipgloss.NewStyle().Bold(true).Foreground(cyan).Render("just -l"),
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

	// Assemble all parts
	return lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		subtitle,
		usageHeader,
		usageContent,
		optionsHeader,
		optionsContent,
		infoBox,
	)
}
