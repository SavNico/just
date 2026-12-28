package tui

import (
	"fmt"
	"strings"

	"github.com/SavNico/just/internal/domain"
	"github.com/charmbracelet/lipgloss"
)

func padRight(s string, w int) string {
	if len(s) < w {
		return s + strings.Repeat(" ", w-len(s))
	}
	return s
}

func wrapText(text string, limit int) []string {
	if len(text) == 0 {
		return []string{""}
	}
	var lines []string
	var current string

	words := strings.Split(text, " ")
	for _, word := range words {
		if len(word) == 0 {
			continue
		}
		// If a single word is longer than the limit (e.g. a long path or command), split it
		for len(word) > limit {
			part := word[:limit]
			if len(current) > 0 {
				lines = append(lines, current)
				current = ""
			}
			lines = append(lines, part)
			word = word[limit:]
		}

		if len(current) == 0 {
			current = word
		} else if len(current)+1+len(word) > limit {
			lines = append(lines, current)
			current = word
		} else {
			current += " " + word
		}
	}
	if len(current) > 0 {
		lines = append(lines, current)
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func RenderCommandsTable(commands []domain.CommandInfo, selectedIdx int, termWidth int) string {
	if len(commands) == 0 {
		return "No commands registered yet.\n"
	}

	// Calculate column widths based on content size
	wTitle := 5 // length of "ALIAS"
	wCmd := 7   // length of "COMMAND"

	for _, cmd := range commands {
		if len(cmd.Title) > wTitle {
			wTitle = len(cmd.Title)
		}
		if len(cmd.Command) > wCmd {
			wCmd = len(cmd.Command)
		}
	}

	if termWidth < 40 {
		termWidth = 40
	}
	availColWidth := termWidth - 15

	// Cap wTitle and wCmd at 1/4 of terminal width
	limitTC := termWidth / 4
	if limitTC < 10 {
		limitTC = 10
	}

	if wTitle > limitTC {
		wTitle = limitTC
	}
	if wCmd > limitTC {
		wCmd = limitTC
	}

	// Remaining width is split between DESCRIPTION and DIRECTORY (60/40)
	remWidth := availColWidth - wTitle - wCmd
	if remWidth < 20 {
		remWidth = 20
	}

	wDesc := int(float64(remWidth) * 0.60)
	if wDesc < 12 {
		wDesc = 12
	}
	wDir := remWidth - wDesc
	if wDir < 8 {
		wDir = 8
	}

	// Stylize table elements
	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(purple)
	titleColStyle := lipgloss.NewStyle().Foreground(cyan).Bold(true)
	cmdColStyle := lipgloss.NewStyle().Foreground(white)
	descColStyle := lipgloss.NewStyle().Foreground(gray)
	dirColStyle := lipgloss.NewStyle().Foreground(gray).Italic(true)
	borderStyle := lipgloss.NewStyle().Foreground(purple)

	// Create borders
	topBorder := borderStyle.Render("┌" + strings.Repeat("─", wTitle+2) + "┬" + strings.Repeat("─", wCmd+2) + "┬" + strings.Repeat("─", wDesc+2) + "┬" + strings.Repeat("─", wDir+2) + "┐")
	midBorder := borderStyle.Render("├" + strings.Repeat("─", wTitle+2) + "┼" + strings.Repeat("─", wCmd+2) + "┼" + strings.Repeat("─", wDesc+2) + "┼" + strings.Repeat("─", wDir+2) + "┤")
	botBorder := borderStyle.Render("└" + strings.Repeat("─", wTitle+2) + "┴" + strings.Repeat("─", wCmd+2) + "┴" + strings.Repeat("─", wDesc+2) + "┴" + strings.Repeat("─", wDir+2) + "┘")

	var sb strings.Builder
	sb.WriteString(topBorder)
	sb.WriteString("\n")

	headerRow := lipgloss.JoinHorizontal(
		lipgloss.Top,
		borderStyle.Render("│ "),
		headerStyle.Width(wTitle).Render("ALIAS"),
		borderStyle.Render(" │ "),
		headerStyle.Width(wCmd).Render("COMMAND"),
		borderStyle.Render(" │ "),
		headerStyle.Width(wDesc).Render("DESCRIPTION"),
		borderStyle.Render(" │ "),
		headerStyle.Width(wDir).Render("DIRECTORY"),
		borderStyle.Render(" │"),
	)
	sb.WriteString(headerRow)
	sb.WriteString("\n")
	sb.WriteString(midBorder)
	sb.WriteString("\n")

	for idx, cmd := range commands {
		titleLines := wrapText(cmd.Title, wTitle)
		cmdLines := wrapText(cmd.Command, wCmd)
		descLines := wrapText(cmd.Description, wDesc)
		dirVal := cmd.Directory
		if dirVal == "" {
			dirVal = "-"
		}
		dirLines := wrapText(dirVal, wDir)

		maxLines := len(titleLines)
		if len(cmdLines) > maxLines {
			maxLines = len(cmdLines)
		}
		if len(descLines) > maxLines {
			maxLines = len(descLines)
		}
		if len(dirLines) > maxLines {
			maxLines = len(dirLines)
		}

		for i := 0; i < maxLines; i++ {
			var tLine, cLine, dLine, rLine string
			if i < len(titleLines) {
				tLine = titleLines[i]
			}
			if i < len(cmdLines) {
				cLine = cmdLines[i]
			}
			if i < len(descLines) {
				dLine = descLines[i]
			}
			if i < len(dirLines) {
				rLine = dirLines[i]
			}

			var (
				tCell = titleColStyle.Render(padRight(tLine, wTitle))
				cCell = cmdColStyle.Render(padRight(cLine, wCmd))
				dCell = descColStyle.Render(padRight(dLine, wDesc))
				rCell = dirColStyle.Render(padRight(rLine, wDir))
			)

			if idx == selectedIdx {
				highlightStyle := lipgloss.NewStyle().Background(purple).Foreground(white).Bold(true)
				tCell = highlightStyle.Render(padRight(tLine, wTitle))
				cCell = highlightStyle.Render(padRight(cLine, wCmd))
				dCell = highlightStyle.Render(padRight(dLine, wDesc))
				rCell = highlightStyle.Render(padRight(rLine, wDir))
			}

			sb.WriteString(fmt.Sprintf("%s %s %s %s %s %s %s %s %s\n",
				borderStyle.Render("│"),
				tCell,
				borderStyle.Render("│"),
				cCell,
				borderStyle.Render("│"),
				dCell,
				borderStyle.Render("│"),
				rCell,
				borderStyle.Render("│"),
			))
		}
	}
	sb.WriteString(botBorder)

	return sb.String()
}
