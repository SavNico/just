package tui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func expandTilde(path string) string {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			rest := strings.TrimPrefix(path, "~")
			rest = strings.TrimPrefix(rest, "/")
			rest = strings.TrimPrefix(rest, "\\")
			if rest == "" {
				return home
			}
			return filepath.Join(home, rest)
		}
	}
	return path
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	// If there is an error, only Esc can clear it and go back to menu
	if m.err != nil {
		if msg, ok := msg.(tea.KeyMsg); ok {
			if msg.Type == tea.KeyEsc {
				m.err = nil
				if m.fromCLI {
					return m, tea.Quit
				}
				m.state = stateMenu
				return m, nil
			}
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.textInput.Width = msg.Width - 25
		if m.textInput.Width < 20 {
			m.textInput.Width = 20
		}
	}

	switch m.state {
	case stateMenu:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "up", "k":
				if m.cursor > 0 {
					m.cursor--
				}
			case "down", "j":
				if m.cursor < len(m.choices)-1 {
					m.cursor++
				}
			case "enter":
				selected := m.choices[m.cursor]
				switch selected {
				case "Exit":
					return m, tea.Quit
				case "Add Command":
					m.state = stateAddSaveLocation
					m.saveLocCursor = 0
					return m, nil
				case "List Commands", "Delete Command", "Edit Command", "Search Commands":
					m.state = stateList
					m.listCursor = 0
					switch selected {
					case "List Commands":
						m.listMode = modeList
					case "Delete Command":
						m.listMode = modeDelete
					case "Edit Command":
						m.listMode = modeEdit
					}

					_, cfg, err := storage.LoadGlobal()
					if err != nil {
						m.err = err
						return m, nil
					}
					m.showCommands(cfg)
					if selected == "Search Commands" {
						m.startSearch()
						return m, textinput.Blink
					}
					return m, nil
				}
			}
		}

	case stateSearch:
		return m.updateSearch(msg)

	case stateList:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "up", "k":
				if m.listCursor > 0 {
					m.listCursor--
				}
			case "down", "j":
				if m.listCursor < len(m.commands)-1 {
					m.listCursor++
				}
			case "enter":
				if len(m.commands) > 0 && m.listCursor >= 0 && m.listCursor < len(m.commands) {
					switch m.listMode {
					case modeList:
						// Set the command to run and exit the TUI
						m.commandToRun = m.commands[m.listCursor].Title
						return m, tea.Quit
					case modeDelete:
						m.state = stateConfirmDelete
					case modeEdit:
						return m.startEditing(m.commands[m.listCursor])
					}
				}
			case "e":
				if len(m.commands) > 0 && m.listCursor >= 0 && m.listCursor < len(m.commands) {
					if m.listMode == modeList || m.listMode == modeEdit {
						return m.startEditing(m.commands[m.listCursor])
					}
				}
			case "d", "x":
				if m.listCursor >= 0 && m.listCursor < len(m.commands) {
					m.state = stateConfirmDelete
				}
			case "u":
				if m.lastDelete != nil {
					m.err = m.applyDeletion(true)
				}
			case "esc", "q":
				m.state = stateMenu
				return m, nil
			}
		}

	case stateConfirmDelete:
		if key, ok := msg.(tea.KeyMsg); ok {
			switch key.String() {
			case "y", "Y":
				m.err = m.applyDeletion(false)
				m.state = stateList
			case "n", "N", "esc", "q":
				m.state = stateList
			}
		}

	case stateAddSaveLocation:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "up", "k":
				if m.saveLocCursor > 0 {
					m.saveLocCursor--
				}
			case "down", "j":
				if m.saveLocCursor < 2 {
					m.saveLocCursor++
				}
			case "enter":
				switch m.saveLocCursor {
				case 0:
					m.selectedLocType = "current"
					pwd, err := os.Getwd()
					if err != nil {
						m.err = err
						return m, nil
					}
					m.savePath = pwd
					m.state = stateAddCommandInput
					m.textInput.SetValue("")
					m.textInput.Placeholder = "e.g. docker-compose up -d"
					m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Command ❯ ")
					m.textInput.Focus()
					return m, textinput.Blink
				case 1:
					m.selectedLocType = "manual"
					m.state = stateAddPathInput
					m.textInput.SetValue("")
					m.textInput.Placeholder = "e.g. ~/Desktop or /path/to/dir"
					m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Directory Path ❯ ")
					m.textInput.Focus()
					return m, textinput.Blink
				default:
					m.selectedLocType = "none"
					m.savePath = ""
					m.state = stateAddCommandInput
					m.textInput.SetValue("")
					m.textInput.Placeholder = "e.g. docker-compose up -d"
					m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Command ❯ ")
					m.textInput.Focus()
					return m, textinput.Blink
				}
			case "esc":
				m.state = stateMenu
				return m, nil
			}
		}

	case stateAddPathInput:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.Type {
			case tea.KeyEsc:
				m.state = stateAddSaveLocation
				return m, nil
			case tea.KeyEnter:
				val := strings.TrimSpace(m.textInput.Value())
				if val == "" {
					val = "."
				}
				val = expandTilde(val)
				absVal, err := filepath.Abs(val)
				if err != nil {
					m.err = err
					return m, nil
				}
				m.savePath = absVal
				m.state = stateAddCommandInput
				m.textInput.SetValue("")
				m.textInput.Placeholder = "e.g. docker-compose up -d"
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Command ❯ ")
				m.textInput.Focus()
				return m, textinput.Blink
			}
		}
		m.textInput, cmd = m.textInput.Update(msg)

	case stateAddCommandInput:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.Type {
			case tea.KeyEsc:
				if m.selectedLocType == "manual" {
					m.state = stateAddPathInput
					m.textInput.SetValue(m.savePath)
					m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Directory Path ❯ ")
				} else {
					m.state = stateAddSaveLocation
				}
				return m, nil
			case tea.KeyEnter:
				val := strings.TrimSpace(m.textInput.Value())
				if val != "" {
					m.newCommand = val
					m.state = stateAddTitleInput
					m.textInput.SetValue("")
					m.textInput.Placeholder = "e.g. deploy (no spaces allowed)"
					m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Alias ❯ ")
					m.textInput.Focus()
					return m, textinput.Blink
				}
			}
		}
		m.textInput, cmd = m.textInput.Update(msg)

	case stateAddTitleInput:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.String() == " " {
				return m, nil
			}
			switch msg.Type {
			case tea.KeyEsc:
				m.state = stateAddCommandInput
				m.textInput.SetValue(m.newCommand)
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Command ❯ ")
				return m, nil
			case tea.KeyEnter:
				val := strings.TrimSpace(m.textInput.Value())
				if val != "" && !domain.ValidAlias(val) {
					return m, nil
				}
				if val != "" {
					m.newTitle = val
					m.state = stateAddDescInput
					m.textInput.SetValue("")
					m.textInput.Placeholder = "e.g. Starts deployment of containers"
					m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Description ❯ ")
					m.textInput.Focus()
					return m, textinput.Blink
				}
			}
		}
		m.textInput, cmd = m.textInput.Update(msg)

	case stateAddDescInput:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.Type {
			case tea.KeyEsc:
				m.state = stateAddTitleInput
				m.textInput.SetValue(m.newTitle)
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Alias ❯ ")
				return m, nil
			case tea.KeyEnter:
				val := strings.TrimSpace(m.textInput.Value())
				m.newDesc = val

				globalPath, cfg, err := storage.LoadGlobal()
				if err != nil {
					m.err = err
					return m, nil
				}

				cfg.Upsert(domain.CommandInfo{
					Title:       m.newTitle,
					Command:     m.newCommand,
					Description: m.newDesc,
					Directory:   m.savePath,
				})

				err = storage.Save(globalPath, cfg)
				if err != nil {
					m.err = err
					return m, nil
				}

				m.state = stateMenu
				return m, nil
			}
		}
		m.textInput, cmd = m.textInput.Update(msg)

	case stateEditDirectoryInput:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.Type {
			case tea.KeyEsc:
				if m.listMode == modeSearch {
					m.state = stateSearch
					return m, textinput.Blink
				}
				if m.fromCLI {
					return m, tea.Quit
				}
				m.state = stateList
				return m, nil
			case tea.KeyEnter:
				val := strings.TrimSpace(m.textInput.Value())
				if val != "" {
					val = expandTilde(val)
					absVal, err := filepath.Abs(val)
					if err != nil {
						m.err = err
						return m, nil
					}
					m.editDirectory = absVal
				} else {
					m.editDirectory = ""
				}
				m.state = stateEditCommandInput
				m.textInput.SetValue(m.editCommand)
				m.textInput.Placeholder = "e.g. docker-compose up -d"
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Command ❯ ")
				m.textInput.Focus()
				return m, textinput.Blink
			}
		}
		m.textInput, cmd = m.textInput.Update(msg)

	case stateEditCommandInput:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.Type {
			case tea.KeyEsc:
				m.state = stateEditDirectoryInput
				m.textInput.SetValue(m.editDirectory)
				m.textInput.Placeholder = "e.g. ~/Desktop or /path/to/dir (leave empty for none)"
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Directory Path ❯ ")
				return m, nil
			case tea.KeyEnter:
				val := strings.TrimSpace(m.textInput.Value())
				if val != "" {
					m.editCommand = val
					m.state = stateEditTitleInput
					m.textInput.SetValue(m.editTitle)
					m.textInput.Placeholder = "e.g. deploy (no spaces allowed)"
					m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Alias ❯ ")
					m.textInput.Focus()
					return m, textinput.Blink
				}
			}
		}
		m.textInput, cmd = m.textInput.Update(msg)

	case stateEditTitleInput:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.String() == " " {
				return m, nil
			}
			switch msg.Type {
			case tea.KeyEsc:
				m.state = stateEditCommandInput
				m.textInput.SetValue(m.editCommand)
				m.textInput.Placeholder = "e.g. docker-compose up -d"
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Command ❯ ")
				return m, nil
			case tea.KeyEnter:
				val := strings.TrimSpace(m.textInput.Value())
				if !domain.ValidAlias(val) {
					return m, nil
				}
				m.editTitle = val
				m.state = stateEditDescInput
				m.textInput.SetValue(m.editDesc)
				m.textInput.Placeholder = "e.g. Starts deployment of containers"
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Description ❯ ")
				m.textInput.Focus()
				return m, textinput.Blink
			}
		}
		m.textInput, cmd = m.textInput.Update(msg)

	case stateEditDescInput:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.Type {
			case tea.KeyEsc:
				m.state = stateEditTitleInput
				m.textInput.SetValue(m.editTitle)
				m.textInput.Placeholder = "e.g. deploy (no spaces allowed)"
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Alias ❯ ")
				return m, nil
			case tea.KeyEnter:
				val := strings.TrimSpace(m.textInput.Value())
				m.editDesc = val

				globalPath, cfg, err := storage.LoadGlobal()
				if err != nil {
					m.err = err
					return m, nil
				}

				err = cfg.Edit(m.editingOriginalTitle, domain.CommandInfo{
					Title:       m.editTitle,
					Command:     m.editCommand,
					Description: m.editDesc,
					Directory:   m.editDirectory,
				})
				if err != nil {
					m.err = err
					return m, nil
				}

				err = storage.Save(globalPath, cfg)
				if err != nil {
					m.err = err
					return m, nil
				}

				m.showCommands(cfg)
				m.editSaved = true
				if m.listMode == modeSearch {
					m.state = stateSearch
					m.filterSearch()
					return m, textinput.Blink
				}

				if m.fromCLI {
					return m, tea.Quit
				}

				m.state = stateMenu
				return m, nil
			}
		}
		m.textInput, cmd = m.textInput.Update(msg)
	}

	return m, cmd
}
