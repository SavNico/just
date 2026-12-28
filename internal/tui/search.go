package tui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type match struct {
	command domain.CommandInfo
	rank    int
}

type palette struct {
	input   textinput.Model
	usage   domain.Usage
	matches []match
	cursor  int
	notice  string
	copy    func(string) error
}

func (m *model) startSearch() {
	m.state, m.listMode = stateSearch, modeSearch
	input := textinput.New()
	input.Prompt = cmdKeyStyle.Render("Search ❯ ")
	input.Placeholder = "Alias, description or command"
	input.Width = max(1, m.width-12)
	input.Focus()
	usage, err := storage.LoadUsage()
	m.search = palette{input: input, usage: usage, copy: clipboard.WriteAll}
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
	// Only break text relevance ties. Equal usage retains alphabetical order.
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
				if err := storage.ToggleFavorite(selected.Title); err != nil {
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
	p.input.Width = max(1, m.width-12)
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	if before != p.input.Value() {
		m.filterSearch()
	}
	return m, cmd
}

// SingleLine keeps multiline scripts and control characters within one row.
func SingleLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func (m model) searchView() string {
	p := m.search
	width := max(1, m.width-2)
	muted := lipgloss.NewStyle().Foreground(gray)
	hints := []string{"↑↓ move  Enter run  Esc cancel", "Ctrl+E edit  Ctrl+Y copy", "Ctrl+F favorite"}
	if line := strings.Join(hints, "  "); lipgloss.Width(line) <= width {
		hints = []string{line}
	}
	if p.notice != "" {
		hints = append([]string{SingleLine(p.notice)}, hints...)
	}
	lines := []string{p.input.View()}
	switch {
	case len(m.commands) == 0:
		lines = append(lines, "No commands registered yet.")
	case len(p.matches) == 0:
		lines = append(lines, "No matches. Try a shorter query.")
	default:
		rows := max(1, m.height-len(hints)-3)
		start := max(0, min(p.cursor-rows/2, len(p.matches)-rows))
		for i := start; i < min(start+rows, len(p.matches)); i++ {
			cmd := p.matches[i].command
			stats := p.usage.ByAlias[cmd.Title]
			marker := ""
			if stats.Favorite {
				marker = " ★"
			}
			alias := ansi.Truncate(SingleLine(cmd.Title), max(1, width/3-lipgloss.Width(marker)), "…") + marker
			prefix := "  " + alias
			if i == p.cursor {
				prefix = cmdKeyStyle.Render("❯ " + alias)
			}
			gap := strings.Repeat(" ", max(1, width/3+2-lipgloss.Width(alias)))
			count := fmt.Sprintf("%d runs", stats.Count)
			if stats.Count == 1 {
				count = "1 run "
			}
			lines = append(lines, prefix+gap+muted.Render(count+"  "+SingleLine(cmd.Description)))
		}
		selected := p.matches[p.cursor].command
		dir := selected.Directory
		if dir == "" {
			dir = "(current directory)"
		}
		lines = append(lines, muted.Render("Command    ")+SingleLine(selected.Command),
			muted.Render("Directory  ")+SingleLine(dir))
	}
	for _, hint := range hints {
		lines = append(lines, muted.Render(hint))
	}
	lines = lines[:min(len(lines), max(1, m.height))]
	for i, line := range lines {
		lines[i] = " " + ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}
