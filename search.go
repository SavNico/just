package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type match struct {
	command CommandInfo
	rank    int
}

type palette struct {
	input   textinput.Model
	usage   Usage
	matches []match
	cursor  int
	notice  string
	copy    func(string) error
}

func writeClipboardCmd(name, text string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func copyToClipboard(text string) error {
	return copyToClipboardOS(text, runtime.GOOS, os.Getenv("WAYLAND_DISPLAY"), exec.LookPath, clipboard.WriteAll, writeClipboardCmd)
}

func copyToClipboardOS(
	text, goos, waylandDisplay string,
	lookPath func(string) (string, error),
	nativeWrite func(string) error,
	cmdWrite func(name, text string, args ...string) error,
) error {
	if goos == "linux" {
		hasWlCopy := false
		if _, err := lookPath("wl-copy"); err == nil {
			hasWlCopy = true
		}
		if waylandDisplay != "" && hasWlCopy {
			if err := cmdWrite("wl-copy", text); err == nil {
				return nil
			}
		}
		err := nativeWrite(text)
		if err == nil {
			return nil
		}
		if hasWlCopy {
			if wlErr := cmdWrite("wl-copy", text); wlErr == nil {
				return nil
			}
		}
		return errors.New("clipboard unavailable on Linux (install wl-copy for Wayland, or xclip/xsel for X11)")
	}
	return nativeWrite(text)
}

func (m *model) startSearch() {
	m.state, m.listMode = stateSearch, modeSearch
	input := textinput.New()
	input.Prompt = cmdKeyStyle.Render("Find ❯ ")
	input.Placeholder = "Alias, description or command..."
	input.Width = max(1, m.width-24)
	input.Focus()
	usage, err := loadUsage()
	m.search = palette{input: input, usage: usage, copy: copyToClipboard}
	if err != nil {
		m.search.notice = fmt.Sprintf("Usage unavailable: %v", err)
	}
	m.filterSearch()
}

const noMatch = 4

// Lower ranks are better. A fuzzy match cannot span multiple fields.
func fieldRank(field, query string) int {
	field = strings.ToLower(field)
	switch {
	case field == query:
		return 0
	case strings.HasPrefix(field, query):
		return 1
	case strings.Contains(field, query):
		return 2
	}
	for _, r := range query {
		i := strings.IndexRune(field, r)
		if i < 0 {
			return noMatch
		}
		field = field[i+len(string(r)):]
	}
	return 3
}

func (m *model) filterSearch() {
	p := &m.search
	p.matches, p.cursor = nil, 0
	query := strings.ToLower(p.input.Value())
	for _, cmd := range m.commands {
		rank := fieldRank(cmd.Title, query)
		if rank == noMatch {
			other := min(fieldRank(cmd.Description, query), fieldRank(cmd.Command, query))
			if other == noMatch {
				continue
			}
			rank += other
		}
		p.matches = append(p.matches, match{cmd, rank})
	}
	// m.commands is sorted by alias, so a stable sort breaks ties alphabetically.
	slices.SortStableFunc(p.matches, func(a, b match) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		x, y := p.usage.ByAlias[a.command.Title], p.usage.ByAlias[b.command.Title]
		if x.Favorite != y.Favorite {
			if x.Favorite {
				return -1
			}
			return 1
		}
		if x.Count != y.Count {
			return y.Count - x.Count
		}
		return y.Last.At.Compare(x.Last.At)
	})
}

func (m model) updateSearch(msg tea.Msg) (tea.Model, tea.Cmd) {
	p := &m.search
	if key, ok := msg.(tea.KeyMsg); ok {
		p.notice = ""
		switch key.Type {
		case tea.KeyRunes:
			// Bubble Tea can batch fast typing. Keep literal words such as
			// "up" from matching textinput's named-key bindings.
			if len(key.Runes) > 1 {
				key.Paste = true
				msg = key
			}
		case tea.KeyEsc:
			if m.fromCLI {
				return m, tea.Quit
			}
			m.state = stateMenu
			return m, nil
		case tea.KeyUp:
			p.cursor = max(0, p.cursor-1)
			return m, nil
		case tea.KeyDown:
			if p.cursor+1 < len(p.matches) {
				p.cursor++
			}
			return m, nil
		case tea.KeyPgUp:
			p.cursor = max(0, p.cursor-5)
			return m, nil
		case tea.KeyPgDown:
			if len(p.matches) > 0 {
				p.cursor = min(len(p.matches)-1, p.cursor+5)
			}
			return m, nil
		case tea.KeyEnter, tea.KeyCtrlE, tea.KeyCtrlY, tea.KeyCtrlF:
			if len(p.matches) == 0 {
				return m, nil
			}
			selected := p.matches[p.cursor].command
			switch key.Type {
			case tea.KeyEnter:
				m.commandToRun = selected.Title
				return m, tea.Quit
			case tea.KeyCtrlE:
				return m.startEditing(selected)
			case tea.KeyCtrlF:
				if p.usage.ByAlias == nil {
					p.notice = "Favorite failed: usage unavailable"
					return m, nil
				}
				if err := toggleFavorite(selected.Title); err != nil {
					p.notice = fmt.Sprintf("Favorite failed: %v", err)
					return m, nil
				}
				p.usage.ToggleFavorite(selected.Title)
				m.filterSearch()
				p.cursor = slices.IndexFunc(p.matches, func(item match) bool {
					return item.command.Title == selected.Title
				})
				return m, nil
			case tea.KeyCtrlY:
				p.notice = "Copied command"
				if err := p.copy(selected.Command); err != nil {
					p.notice = fmt.Sprintf("Copy failed: %v", err)
				}
				return m, nil
			}
		}
	}
	before := p.input.Value()
	p.input.Width = max(1, m.width-24)
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	if before != p.input.Value() {
		m.filterSearch()
	}
	return m, cmd
}

// singleLine keeps multiline scripts and control characters within one row.
func singleLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func (m model) searchView() string {
	p := m.search
	innerWidth := max(20, m.width-4)
	header := renderTUIHeader(m.width, "Search")
	muted := lipgloss.NewStyle().Foreground(gray)
	compact := m.height > 0 && m.height < 13

	// Match count label shown on the right side of the search bar
	var matchLabel string
	switch len(p.matches) {
	case 0:
		matchLabel = "0 matches"
	case 1:
		matchLabel = "1 match"
	default:
		matchLabel = fmt.Sprintf("%d of %d", p.cursor+1, len(p.matches))
	}
	counterView := muted.Render(matchLabel)

	// Adjust input view width inside box (border=2, padding=2, counter+gap)
	boxInnerWidth := max(10, innerWidth-4)
	if compact {
		boxInnerWidth = innerWidth
	}
	inputWidth := max(8, boxInnerWidth-lipgloss.Width(p.input.Prompt)-lipgloss.Width(matchLabel)-2)
	inputCopy := p.input
	inputCopy.Width = inputWidth
	leftInput := inputCopy.View()
	gap := max(1, boxInnerWidth-lipgloss.Width(leftInput)-lipgloss.Width(counterView))
	searchRow := ansi.Truncate(leftInput+strings.Repeat(" ", gap)+counterView, boxInnerWidth, "…")

	var searchBlock string
	if compact {
		searchBlock = searchRow
	} else {
		searchBlock = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(purple).
			Padding(0, 1).
			Width(innerWidth - 2).
			Render(searchRow)
	}

	// Footer (optional notice line above hints)
	footerLines := []string{}
	if p.notice != "" {
		noticeStyle := lipgloss.NewStyle().Foreground(cyan).Bold(true)
		if strings.HasPrefix(p.notice, "Copy failed") || strings.HasPrefix(p.notice, "Favorite failed") || strings.HasPrefix(p.notice, "Usage unavailable") {
			noticeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
		}
		footerLines = append(footerLines, ansi.Truncate(noticeStyle.Render(singleLine(p.notice)), innerWidth, "…"))
	}
	hintText := "↑/↓ move · Enter run · ^E edit · ^Y copy · ^F fav · Esc back"
	footerLines = append(footerLines, muted.Render(ansi.Truncate(hintText, innerWidth, "…")))
	footer := strings.Join(footerLines, "\n")

	// Reserve lines for header, search box, preview card, and footer
	var previewBlock string
	previewHeight := 0
	if len(p.matches) > 0 {
		selected := p.matches[p.cursor].command
		dir := selected.Directory
		if dir == "" {
			dir = "(current directory)"
		}
		labelStyle := lipgloss.NewStyle().Foreground(purple).Bold(true)
		valMax := max(8, boxInnerWidth-12)
		cmdVal := ansi.Truncate(singleLine(selected.Command), valMax, "…")
		dirVal := ansi.Truncate(singleLine(dir), valMax, "…")
		previewInner := labelStyle.Render("Command   ") + lipgloss.NewStyle().Foreground(white).Render(cmdVal) + "\n" +
			labelStyle.Render("Directory ") + muted.Render(dirVal)
		if compact {
			previewBlock = previewInner
			previewHeight = 2
		} else {
			previewBlock = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(purple).
				Padding(0, 1).
				Width(innerWidth - 2).
				Render(previewInner)
			previewHeight = len(strings.Split(previewBlock, "\n"))
		}
	}

	headerHeight := len(strings.Split(header, "\n"))
	searchHeight := len(strings.Split(searchBlock, "\n"))
	footerHeight := len(footerLines)
	// Keep 1 line spare between results and preview when possible
	rows := 10
	if m.height > 0 {
		rows = max(1, m.height-headerHeight-searchHeight-previewHeight-footerHeight)
	}

	var listLines []string
	switch {
	case len(m.commands) == 0:
		listLines = append(listLines, muted.Render("  No commands registered yet."))
	case len(p.matches) == 0:
		listLines = append(listLines, muted.Render("  No matches. Try a shorter query."))
	default:
		start := max(0, min(p.cursor-rows/2, len(p.matches)-rows))
		end := min(start+rows, len(p.matches))

		// Dynamic alias column width so short aliases don't leave huge blank gaps
		aliasCol := 10
		for i := start; i < end; i++ {
			cmd := p.matches[i].command
			extra := 0
			if p.usage.ByAlias[cmd.Title].Favorite {
				extra = 2 // " ★"
			}
			w := lipgloss.Width(singleLine(cmd.Title)) + extra
			if w > aliasCol {
				aliasCol = w
			}
		}
		maxAliasCol := max(14, innerWidth/3)
		if aliasCol > maxAliasCol {
			aliasCol = maxAliasCol
		}

		highlightStyle := lipgloss.NewStyle().Background(purple).Foreground(white).Bold(true)
		for i := start; i < end; i++ {
			cmd := p.matches[i].command
			stats := p.usage.ByAlias[cmd.Title]
			marker := ""
			if stats.Favorite {
				marker = " ★"
			}
			alias := ansi.Truncate(singleLine(cmd.Title), max(1, aliasCol-lipgloss.Width(marker)), "…") + marker
			aliasPad := strings.Repeat(" ", max(0, aliasCol-lipgloss.Width(alias)))
			count := fmt.Sprintf("%2d runs", stats.Count)
			if stats.Count == 1 {
				count = " 1 run "
			}
			desc := singleLine(cmd.Description)
			rowGap := "  "
			if i == p.cursor {
				plain := "❯ " + alias + aliasPad + rowGap + count + rowGap + desc
				plain = ansi.Truncate(plain, innerWidth, "…")
				pad := strings.Repeat(" ", max(0, innerWidth-lipgloss.Width(plain)))
				listLines = append(listLines, highlightStyle.Render(plain+pad))
			} else {
				aliasStyled := lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("  " + alias + aliasPad)
				if stats.Favorite {
					aliasStyled = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("  "+strings.TrimSuffix(alias, " ★")) +
						lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Bold(true).Render(" ★") +
						aliasPad
				}
				rest := muted.Render(rowGap + count + rowGap + desc)
				listLines = append(listLines, ansi.Truncate(aliasStyled+rest, innerWidth, "…"))
			}
		}
	}

	var middleParts []string
	middleParts = append(middleParts, searchBlock)
	middleParts = append(middleParts, strings.Join(listLines, "\n"))
	if previewBlock != "" {
		middleParts = append(middleParts, previewBlock)
	}
	content := strings.Join(middleParts, "\n")

	tuiOutput := clampViewHeight(header, content, footer, m.height)
	return lipgloss.NewStyle().MarginLeft(2).Render(tuiOutput)
}
