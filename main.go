package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

const version = "0.1.7"

type CommandInfo struct {
	Title       string `json:"title"`
	Command     string `json:"command"`
	Description string `json:"description"`
	Directory   string `json:"directory"`
}

type Config struct {
	Commands []CommandInfo `json:"commands"`
}

func getGlobalConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "just", "just.json"), nil
}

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

func loadConfig(path string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	err = json.Unmarshal(data, &cfg)
	return cfg, err
}

func saveConfig(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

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

// TUI Model definition
type listMode int

const (
	modeList listMode = iota
	modeDelete
	modeEdit
)

type sessionState int

const (
	stateMenu sessionState = iota
	stateList
	stateAddSaveLocation
	stateAddPathInput
	stateAddCommandInput
	stateAddTitleInput
	stateAddDescInput
	stateEditDirectoryInput
	stateEditCommandInput
	stateEditTitleInput
	stateEditDescInput
)

type model struct {
	state         sessionState
	listMode      listMode
	choices       []string
	cursor        int
	saveLocCursor int
	listCursor    int
	commands      []CommandInfo
	commandToRun  string
	width         int

	// Form data
	selectedLocType string
	savePath        string
	newCommand      string
	newTitle        string
	newDesc         string

	// Edit form data
	fromCLI              bool
	editSaved            bool
	editingOriginalTitle string
	editDirectory        string
	editCommand          string
	editTitle            string
	editDesc             string

	textInput textinput.Model
	err       error
}

func initialModel() model {
	ti := textinput.New()
	ti.Focus()
	ti.CharLimit = 312
	ti.Width = 60

	return model{
		state:        stateMenu,
		listMode:     modeList,
		choices:      []string{"Add Command", "Edit Command", "List Commands", "Delete Command", "Exit"},
		cursor:       0,
		listCursor:   0,
		commands:     []CommandInfo{},
		commandToRun: "",
		width:        80,
		textInput:    ti,
		err:          nil,
	}
}

func (m model) Init() tea.Cmd {
	return textinput.Blink
}

func (m model) startEditing(cmd CommandInfo) (model, tea.Cmd) {
	m.editingOriginalTitle = cmd.Title
	m.editDirectory = cmd.Directory
	m.editCommand = cmd.Command
	m.editTitle = cmd.Title
	m.editDesc = cmd.Description

	m.state = stateEditDirectoryInput
	m.textInput.SetValue(cmd.Directory)
	m.textInput.Placeholder = "e.g. ~/Desktop or /path/to/dir (leave empty for none)"
	m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Directory Path ❯ ")
	m.textInput.Focus()
	return m, textinput.Blink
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
				case "List Commands", "Delete Command", "Edit Command":
					m.state = stateList
					m.listCursor = 0
					switch selected {
					case "List Commands":
						m.listMode = modeList
					case "Delete Command":
						m.listMode = modeDelete
					default:
						m.listMode = modeEdit
					}

					globalPath, err := getGlobalConfigPath()
					if err == nil {
						cfg, err := loadConfig(globalPath)
						if err == nil {
							m.commands = cfg.Commands
							sort.Slice(m.commands, func(i, j int) bool {
								return m.commands[i].Title < m.commands[j].Title
							})
						}
					}
					return m, nil
				}
			}
		}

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
						// Delete command
						titleToDelete := m.commands[m.listCursor].Title
						globalPath, _ := getGlobalConfigPath()
						cfg, err := loadConfig(globalPath)
						if err == nil {
							var newCmds []CommandInfo
							for _, cmd := range cfg.Commands {
								if cmd.Title != titleToDelete {
									newCmds = append(newCmds, cmd)
								}
							}
							cfg.Commands = newCmds
							err = saveConfig(globalPath, cfg)
							if err == nil {
								m.commands = newCmds
								sort.Slice(m.commands, func(i, j int) bool {
									return m.commands[i].Title < m.commands[j].Title
								})
								if m.listCursor >= len(m.commands) {
									m.listCursor = len(m.commands) - 1
								}
								if m.listCursor < 0 {
									m.listCursor = 0
								}
							} else {
								m.err = err
							}
						}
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
				// Allow d or x as alternative deletion shortcut
				if len(m.commands) > 0 && m.listCursor >= 0 && m.listCursor < len(m.commands) {
					titleToDelete := m.commands[m.listCursor].Title
					globalPath, _ := getGlobalConfigPath()
					cfg, err := loadConfig(globalPath)
					if err == nil {
						var newCmds []CommandInfo
						for _, cmd := range cfg.Commands {
							if cmd.Title != titleToDelete {
								newCmds = append(newCmds, cmd)
							}
						}
						cfg.Commands = newCmds
						err = saveConfig(globalPath, cfg)
						if err == nil {
							m.commands = newCmds
							sort.Slice(m.commands, func(i, j int) bool {
								return m.commands[i].Title < m.commands[j].Title
							})
							if m.listCursor >= len(m.commands) {
								m.listCursor = len(m.commands) - 1
							}
							if m.listCursor < 0 {
								m.listCursor = 0
							}
						} else {
							m.err = err
						}
					}
				}
			case "esc", "q":
				m.state = stateMenu
				return m, nil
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
				if strings.Contains(val, " ") {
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

				globalPath, err := getGlobalConfigPath()
				if err != nil {
					m.err = err
					return m, nil
				}

				cfg, err := loadConfig(globalPath)
				if err != nil {
					m.err = err
					return m, nil
				}

				found := false
				for i, cmd := range cfg.Commands {
					if cmd.Title == m.newTitle {
						cfg.Commands[i] = CommandInfo{
							Title:       m.newTitle,
							Command:     m.newCommand,
							Description: m.newDesc,
							Directory:   m.savePath,
						}
						found = true
						break
					}
				}
				if !found {
					cfg.Commands = append(cfg.Commands, CommandInfo{
						Title:       m.newTitle,
						Command:     m.newCommand,
						Description: m.newDesc,
						Directory:   m.savePath,
					})
				}

				err = saveConfig(globalPath, cfg)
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
				if strings.Contains(val, " ") || val == "" {
					return m, nil
				}
				if val != m.editingOriginalTitle {
					for _, cmd := range m.commands {
						if cmd.Title == val {
							m.err = fmt.Errorf("alias '%s' is already in use by another command", val)
							return m, nil
						}
					}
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

				globalPath, err := getGlobalConfigPath()
				if err != nil {
					m.err = err
					return m, nil
				}

				cfg, err := loadConfig(globalPath)
				if err != nil {
					m.err = err
					return m, nil
				}

				found := false
				for i, cmd := range cfg.Commands {
					if cmd.Title == m.editingOriginalTitle {
						cfg.Commands[i] = CommandInfo{
							Title:       m.editTitle,
							Command:     m.editCommand,
							Description: m.editDesc,
							Directory:   m.editDirectory,
						}
						found = true
						break
					}
				}
				if !found {
					cfg.Commands = append(cfg.Commands, CommandInfo{
						Title:       m.editTitle,
						Command:     m.editCommand,
						Description: m.editDesc,
						Directory:   m.editDirectory,
					})
				}

				err = saveConfig(globalPath, cfg)
				if err != nil {
					m.err = err
					return m, nil
				}

				m.commands = cfg.Commands
				sort.Slice(m.commands, func(i, j int) bool {
					return m.commands[i].Title < m.commands[j].Title
				})

				m.editSaved = true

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

func (m model) View() string {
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
			tableStr, err := formatCommandsTable(m.listCursor, m.width)
			if err != nil {
				content = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true).Render(fmt.Sprintf("Error loading table: %v", err))
			} else {
				var header string
				switch m.listMode {
				case modeList:
					header = sectionHeaderStyle.Render("REGISTERED COMMANDS (Select command to run):")
				case modeDelete:
					header = sectionHeaderStyle.Render("DELETE COMMAND (Select command to delete):")
				default:
					header = sectionHeaderStyle.Render("EDIT COMMAND (Select command to edit):")
				}
				content = lipgloss.JoinVertical(
					lipgloss.Left,
					header,
					tableStr,
				)
			}
			switch m.listMode {
			case modeList:
				footer = footerStyleCopy.Render("Use ↑/↓ or j/k to navigate. Press Enter to run, 'e' to edit, Esc or 'q' to return.")
			case modeDelete:
				footer = footerStyleCopy.Render("Use ↑/↓ or j/k to navigate. Press Enter to delete, Esc or 'q' to return.")
			default:
				footer = footerStyleCopy.Render("Use ↑/↓ or j/k to navigate. Press Enter or 'e' to edit, Esc or 'q' to return.")
			}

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

func main() {
	args := os.Args[1:]

	// If no arguments, launch TUI
	if len(args) == 0 {
		p := tea.NewProgram(initialModel(), tea.WithAltScreen())
		m, err := p.Run()
		if err != nil {
			fmt.Printf("Error starting TUI: %v\n", err)
			os.Exit(1)
		}

		if finalModel, ok := m.(model); ok {
			if finalModel.commandToRun != "" {
				executeCommand(finalModel.commandToRun, nil)
			}
		}
		return
	}

	// Handle special flags
	switch args[0] {
	case "-v", "--version":
		fmt.Printf("just version %s\n", version)
		return
	case "-h", "--help":
		printHelp()
		return
	case "-l", "--list":
		listCommands()
		return
	case "-e", "--edit":
		if len(args) < 2 {
			fmt.Println("Error: please specify the command alias to edit.")
			fmt.Println("Usage: just -e <alias>")
			os.Exit(1)
		}
		editCommand(args[1])
		return
	case "-d", "--delete":
		if len(args) < 2 {
			fmt.Println("Error: please specify the command alias to delete.")
			fmt.Println("Usage: just -d <alias>")
			os.Exit(1)
		}
		deleteCommand(args[1])
		return
	case "__complete":
		completeAliases()
		return
	case "--completion", "completion":
		if len(args) < 2 {
			fmt.Println("Error: please specify the target shell (powershell, zsh, bash, fish).")
			fmt.Println("Usage: just --completion <shell>")
			os.Exit(1)
		}
		printCompletion(args[1])
		return
	case "--install-completion", "install-completion":
		installCompletion()
		return
	}

	// Execute command by title
	title := args[0]
	extraArgs := args[1:]
	executeCommand(title, extraArgs)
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
		renderUsageRow("just", "-e <alias>", availWidth),
		renderUsageRow("just", "-d <alias>", availWidth),
		renderUsageRow("just", "--completion <shell>", availWidth),
	}, "\n")

	// Options section
	optionsHeader := sectionHeaderStyle.Render("OPTIONS")
	optionsContent := strings.Join([]string{
		renderOptionRow("-h, --help", "Show this help menu", availWidth),
		renderOptionRow("-v, --version", "Show version information", availWidth),
		renderOptionRow("-l, --list", "List all registered commands in a table", availWidth),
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

func formatCommandsTable(selectedIdx int, termWidth int) (string, error) {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		return "", err
	}
	cfg, err := loadConfig(globalPath)
	if err != nil {
		return "", err
	}
	commands := cfg.Commands
	if len(commands) == 0 {
		return "No commands registered yet.\n", nil
	}

	sort.Slice(commands, func(i, j int) bool {
		return commands[i].Title < commands[j].Title
	})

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

	return sb.String(), nil
}

func listCommands() {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		w = 80
	}
	tableStr, err := formatCommandsTable(-1, w)
	if err != nil {
		fmt.Printf("Error formatting table: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(tableStr)
}

func editCommand(title string) {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		fmt.Printf("Error getting config path: %v\n", err)
		os.Exit(1)
	}

	cfg, err := loadConfig(globalPath)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		os.Exit(1)
	}

	var targetCmd *CommandInfo
	for _, cmd := range cfg.Commands {
		if cmd.Title == title {
			c := cmd
			targetCmd = &c
			break
		}
	}

	if targetCmd == nil {
		fmt.Printf("Error: command '%s' not found.\n", title)
		fmt.Println("Run 'just -l' to see all available commands.")
		os.Exit(1)
	}

	m := initialModel()
	m.fromCLI = true
	m.commands = cfg.Commands
	m, _ = m.startEditing(*targetCmd)

	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Printf("Error running TUI: %v\n", err)
		os.Exit(1)
	}

	if fm, ok := finalModel.(model); ok && fm.editSaved {
		fmt.Printf("Command '%s' updated successfully.\n", fm.editTitle)
	}
}

func deleteCommand(title string) {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		fmt.Printf("Error getting config path: %v\n", err)
		os.Exit(1)
	}

	cfg, err := loadConfig(globalPath)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		os.Exit(1)
	}

	found := false
	var newCmds []CommandInfo
	for _, cmd := range cfg.Commands {
		if cmd.Title == title {
			found = true
		} else {
			newCmds = append(newCmds, cmd)
		}
	}

	if !found {
		fmt.Printf("Error: command '%s' not found.\n", title)
		os.Exit(1)
	}

	cfg.Commands = newCmds
	err = saveConfig(globalPath, cfg)
	if err != nil {
		fmt.Printf("Error saving config: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Command '%s' deleted successfully.\n", title)
}

// PowerShell recognizes typographic single quotes as string delimiters too.
var powerShellQuotes = strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛")

func quoteShellWord(word, goos string) string {
	if goos == "windows" {
		return "'" + powerShellQuotes.Replace(word) + "'"
	}
	return "'" + strings.ReplaceAll(word, `'`, `'\''`) + "'"
}

// Insert only a fixed shell expansion, never argument data. Track the last
// word across quoted strings, escapes and comments, leaving trailing trivia
// in place. A final comment must not swallow a wrapper's closing ')' or '}'.
func insertExpansion(script, expansion string, powershell bool) string {
	escape := byte('\\')
	if powershell {
		escape = '`'
	}
	var quote byte
	end := 0
	wordStart := true
scan:
	for i := 0; i < len(script); i++ {
		c := script[i]
		switch {
		case c == escape && quote != '\'' && i+1 < len(script):
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || (!powershell && c == '`'):
			quote = c
		case c == '#' && wordStart:
			newline := strings.IndexByte(script[i:], '\n')
			if newline < 0 {
				script += "\n"
				break scan
			}
			i += newline
			continue
		case strings.IndexByte(" \t\r\n;", c) >= 0:
			wordStart = true
			continue
		}
		wordStart = quote == 0 && strings.IndexByte("|&()<>", c) >= 0
		end = i + 1
	}
	if expansion == "" || end == 0 {
		return script
	}
	return script[:end] + " " + expansion + script[end:]
}

func quotedArgs(args []string, goos, separator string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = quoteShellWord(arg, goos)
	}
	return strings.Join(quoted, separator)
}

func powerShellCommand(script string, args []string) string {
	if len(args) == 0 {
		return insertExpansion(script, "", true)
	}
	return "$__justArgs = @(" + quotedArgs(args, "windows", ", ") + "); " + insertExpansion(script, "@__justArgs", true)
}

var usesPositionals = regexp.MustCompile(`\$\{?[1-9@*#]|\b(shift|set)\b`)

func posixCommand(script string, args []string, delegated bool) (setup, command string) {
	if len(args) == 0 {
		return "", insertExpansion(script, "", false)
	}
	if delegated {
		setup = "set -- " + quotedArgs(args, "unix", " ") + "; "
	}
	expansion := `"$@"`
	// If the script uses its own positional parameters, capture our arguments
	// first. A delegated shell function keeps the caller's parameters intact.
	if usesPositionals.MatchString(script) {
		var save strings.Builder
		words := make([]string, len(args))
		for i := range args {
			fmt.Fprintf(&save, "__just_arg_%d=${%d}; ", i+1, i+1)
			words[i] = fmt.Sprintf(`"${__just_arg_%d}"`, i+1)
		}
		if delegated {
			setup = "__just_save() { " + setup + save.String() + "}; __just_save; "
		} else {
			setup = save.String() + "set --; "
		}
		expansion = strings.Join(words, " ")
	}
	return setup, insertExpansion(script, expansion, false)
}

func buildRunFileContent(dir, script, goos string, args ...string) string {
	if dir == "" && len(args) == 0 {
		return script
	}
	if goos == "windows" {
		cmd := powerShellCommand(script, args)
		if dir != "" {
			cmd = fmt.Sprintf("Set-Location %s; %s", quoteShellWord(dir, goos), cmd)
		}
		return "& { " + cmd + " }"
	}
	setup, cmd := posixCommand(script, args, true)
	if dir != "" {
		cmd = fmt.Sprintf("cd %s && %s", quoteShellWord(dir, goos), cmd)
	}
	return "(" + setup + cmd + ")"
}

func buildShellCommand(script string, args ...string) (string, []string) {
	if runtime.GOOS == "windows" {
		shell := "powershell"
		if p, err := exec.LookPath("pwsh"); err == nil && p != "" {
			shell = "pwsh"
		}
		psCmd := fmt.Sprintf("& { %s }; if ($LASTEXITCODE -ne $null -and $LASTEXITCODE -ne 0) { exit $LASTEXITCODE }", powerShellCommand(script, args))
		return shell, []string{"-NoLogo", "-ExecutionPolicy", "Bypass", "-Command", psCmd}
	}
	if len(args) == 0 {
		return "sh", []string{"-c", script}
	}
	setup, cmd := posixCommand(script, args, false)
	return "sh", append([]string{"-c", setup + cmd, "sh"}, args...)
}

func executeCommand(title string, extraArgs []string) {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		fmt.Printf("Error getting config path: %v\n", err)
		os.Exit(1)
	}
	cfg, err := loadConfig(globalPath)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		os.Exit(1)
	}

	var targetCmd *CommandInfo
	for _, cmd := range cfg.Commands {
		if cmd.Title == title {
			targetCmd = &cmd
			break
		}
	}

	if targetCmd == nil {
		fmt.Printf("Error: command '%s' not found.\n", title)
		fmt.Println("Run 'just -l' to see all available commands.")
		os.Exit(1)
	}

	// Check if we should delegate execution to the parent shell via a temp file
	runFile := os.Getenv("JUST_RUN_FILE")
	if runFile != "" {
		exportCmd := buildRunFileContent(targetCmd.Directory, targetCmd.Command, runtime.GOOS, extraArgs...)
		err := os.WriteFile(runFile, []byte(exportCmd), 0600)
		if err != nil {
			fmt.Printf("Error writing command to run file: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	// Execute via shell
	shProg, shArgs := buildShellCommand(targetCmd.Command, extraArgs...)
	c := exec.Command(shProg, shArgs...)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr

	// Set execution directory context if specified
	if targetCmd.Directory != "" {
		c.Dir = targetCmd.Directory
	}

	err = c.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Printf("Error executing command: %v\n", err)
		os.Exit(1)
	}
	os.Exit(0)
}

const zshCompletion = `#compdef just

_just_completion() {
    local curcontext="$curcontext" state line
    typeset -A opt_args

    local -a options
    options=(
        '-h:Show this help menu'
        '--help:Show this help menu'
        '-v:Show version information'
        '--version:Show version information'
        '-l:List all registered commands in a table'
        '--list:List all registered commands in a table'
        '-e:Edit a command by alias'
        '--edit:Edit a command by alias'
        '-d:Delete a command by alias'
        '--delete:Delete a command by alias'
        '--completion:Generate shell completion script'
    )

    if (( CURRENT == 2 )); then
        local -a subcommands
        while IFS=$'\t' read -r alias desc; do
            if [[ -n "$alias" ]]; then
                local safe_alias="${alias//:/\\:}"
                local safe_desc="${desc//:/\\:}"
                if [[ -n "$safe_desc" ]]; then
                    subcommands+=("${safe_alias}:${safe_desc}")
                else
                    subcommands+=("${safe_alias}")
                fi
            fi
        done < <(just __complete 2>/dev/null)

        _describe -t commands 'command' subcommands
        _describe -t options 'option' options
    elif (( CURRENT == 3 )); then
        local prev="${words[2]}"
        if [[ "$prev" == "-e" || "$prev" == "--edit" || "$prev" == "-d" || "$prev" == "--delete" ]]; then
            local -a aliases
            while IFS=$'\t' read -r alias desc; do
                if [[ -n "$alias" ]]; then
                    local safe_alias="${alias//:/\\:}"
                    local safe_desc="${desc//:/\\:}"
                    if [[ -n "$safe_desc" ]]; then
                        aliases+=("${safe_alias}:${safe_desc}")
                    else
                        aliases+=("${safe_alias}")
                    fi
                fi
            done < <(just __complete 2>/dev/null)
            _describe -t commands 'alias' aliases
        elif [[ "$prev" == "--completion" || "$prev" == "completion" ]]; then
            local -a shells
            shells=('powershell:PowerShell completion' 'zsh:Zsh completion' 'bash:Bash completion' 'fish:Fish completion')
            _describe -t shells 'shell' shells
        fi
    fi
}

if ! type compdef >/dev/null 2>&1; then
    autoload -Uz compinit && compinit -C
fi
compdef _just_completion just 2>/dev/null || true
`

const bashCompletion = `_just_completion() {
    local cur prev words cword
    if declare -F _init_completion >/dev/null 2>&1; then
        _init_completion || return
    else
        cur="${COMP_WORDS[COMP_CWORD]}"
        prev="${COMP_WORDS[COMP_CWORD-1]}"
        cword=$COMP_CWORD
    fi

    local options="-h --help -v --version -l --list -e --edit -d --delete --completion"

    if [[ $cword -eq 1 ]]; then
        local aliases=$(just __complete 2>/dev/null | cut -f1)
        COMPREPLY=( $(compgen -W "${options} ${aliases}" -- "$cur") )
        return 0
    elif [[ $cword -eq 2 ]]; then
        if [[ "$prev" == "-e" || "$prev" == "--edit" || "$prev" == "-d" || "$prev" == "--delete" ]]; then
            local aliases=$(just __complete 2>/dev/null | cut -f1)
            COMPREPLY=( $(compgen -W "${aliases}" -- "$cur") )
            return 0
        elif [[ "$prev" == "--completion" || "$prev" == "completion" ]]; then
            COMPREPLY=( $(compgen -W "powershell zsh bash fish" -- "$cur") )
            return 0
        fi
    fi
}

complete -F _just_completion just 2>/dev/null || true
`

const fishCompletion = `# Disable file completions for just
complete -c just -f

# Options
complete -c just -s h -l help -d 'Show this help menu'
complete -c just -s v -l version -d 'Show version information'
complete -c just -s l -l list -d 'List all registered commands in a table'
complete -c just -s e -l edit -d 'Edit a command by alias' -r -a '(just __complete 2>/dev/null | cut -f1)'
complete -c just -s d -l delete -d 'Delete a command by alias' -r -a '(just __complete 2>/dev/null | cut -f1)'
complete -c just -l completion -d 'Generate shell completion script' -r -a 'powershell zsh bash fish'

# Subcommands / aliases
complete -c just -n '__fish_use_subcommand' -a '(just __complete 2>/dev/null)'
`

const powershellCompletion = `Register-ArgumentCompleter -Native -CommandName @('just', 'just.exe') -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)

    $options = @(
        @{ Text = '-h'; Desc = 'Show this help menu' }
        @{ Text = '--help'; Desc = 'Show this help menu' }
        @{ Text = '-v'; Desc = 'Show version information' }
        @{ Text = '--version'; Desc = 'Show version information' }
        @{ Text = '-l'; Desc = 'List all registered commands in a table' }
        @{ Text = '--list'; Desc = 'List all registered commands in a table' }
        @{ Text = '-e'; Desc = 'Edit a command by alias' }
        @{ Text = '--edit'; Desc = 'Edit a command by alias' }
        @{ Text = '-d'; Desc = 'Delete a command by alias' }
        @{ Text = '--delete'; Desc = 'Delete a command by alias' }
        @{ Text = '--completion'; Desc = 'Generate shell completion script' }
        @{ Text = '--install-completion'; Desc = 'Install shell completion into shell config' }
    )

    $elements = @($commandAst.CommandElements)
    $prev = ''
    if ($elements.Count -gt 1) {
        if ($wordToComplete -ne '') {
            if ($elements.Count -ge 2) {
                $prev = $elements[$elements.Count - 2].Extent.Text
            }
        } else {
            $prev = $elements[$elements.Count - 1].Extent.Text
        }
    }

    if ($prev -in @('-e', '--edit', '-d', '--delete')) {
        $rawAliases = just __complete 2>$null
        if ($rawAliases) {
            foreach ($line in $rawAliases) {
                $parts = $line -split "` + "`" + `t", 2
                $aliasName = $parts[0]
                $desc = if ($parts.Count -gt 1) { $parts[1] } else { $aliasName }
                if ($aliasName -like "$wordToComplete*") {
                    [System.Management.Automation.CompletionResult]::new($aliasName, $aliasName, [System.Management.Automation.CompletionResultType]::ParameterValue, $desc)
                }
            }
        }
        return
    }

    if ($prev -in @('--completion', 'completion')) {
        $shells = @('powershell', 'pwsh', 'zsh', 'bash', 'fish')
        foreach ($sh in $shells) {
            if ($sh -like "$wordToComplete*") {
                [System.Management.Automation.CompletionResult]::new($sh, $sh, [System.Management.Automation.CompletionResultType]::ParameterValue, "$sh completion")
            }
        }
        return
    }

    foreach ($opt in $options) {
        if ($opt.Text -like "$wordToComplete*") {
            [System.Management.Automation.CompletionResult]::new($opt.Text, $opt.Text, [System.Management.Automation.CompletionResultType]::ParameterName, $opt.Desc)
        }
    }

    $rawAliases = just __complete 2>$null
    if ($rawAliases) {
        foreach ($line in $rawAliases) {
            $parts = $line -split "` + "`" + `t", 2
            $aliasName = $parts[0]
            $desc = if ($parts.Count -gt 1) { $parts[1] } else { $aliasName }
            if ($aliasName -like "$wordToComplete*") {
                [System.Management.Automation.CompletionResult]::new($aliasName, $aliasName, [System.Management.Automation.CompletionResultType]::ParameterValue, $desc)
            }
        }
    }
}
`

func formatAliasesCompletion(cfg Config) string {
	var sb strings.Builder
	for _, cmd := range cfg.Commands {
		desc := cmd.Description
		if desc == "" {
			desc = cmd.Command
		}
		desc = strings.ReplaceAll(desc, "\t", " ")
		desc = strings.ReplaceAll(desc, "\n", " ")
		sb.WriteString(fmt.Sprintf("%s\t%s\n", cmd.Title, desc))
	}
	return sb.String()
}

func completeAliases() {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		return
	}
	cfg, err := loadConfig(globalPath)
	if err != nil {
		return
	}
	fmt.Print(formatAliasesCompletion(cfg))
}

func printCompletion(shell string) {
	switch strings.ToLower(shell) {
	case "zsh":
		fmt.Print(zshCompletion)
	case "bash":
		fmt.Print(bashCompletion)
	case "fish":
		fmt.Print(fishCompletion)
	case "powershell", "pwsh", "ps1":
		fmt.Print(powershellCompletion)
	default:
		fmt.Printf("Unsupported shell '%s'. Supported shells are: powershell, zsh, bash, fish\n", shell)
		os.Exit(1)
	}
}

func appendIfNotPresent(filePath, content, header string) bool {
	data, err := os.ReadFile(filePath)
	if err == nil && strings.Contains(string(data), "just --completion") {
		return false
	}
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return false
	}
	f, err := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return false
	}
	defer f.Close()

	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		f.WriteString("\n")
	}
	f.WriteString("\n" + header + "\n" + content + "\n")
	return true
}

func installCompletion() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("Error getting home directory: %v\n", err)
		os.Exit(1)
	}

	shell := os.Getenv("SHELL")
	installedAny := false

	zshRc := filepath.Join(home, ".zshrc")
	bashRc := filepath.Join(home, ".bashrc")
	fishConfig := filepath.Join(home, ".config", "fish", "config.fish")

	// If .zshrc exists or shell is zsh
	if _, err := os.Stat(zshRc); err == nil || strings.Contains(shell, "zsh") {
		if appendIfNotPresent(zshRc, `eval "$(just --completion zsh)"`, "# just shell completion") {
			fmt.Printf("✔ Shell autocompletion enabled in %s\n", zshRc)
			installedAny = true
		}
	}

	// If .bashrc exists or shell is bash
	if _, err := os.Stat(bashRc); err == nil || strings.Contains(shell, "bash") {
		if appendIfNotPresent(bashRc, `eval "$(just --completion bash)"`, "# just shell completion") {
			fmt.Printf("✔ Shell autocompletion enabled in %s\n", bashRc)
			installedAny = true
		}
	}

	// If fish config directory exists or shell is fish
	if _, err := os.Stat(filepath.Dir(fishConfig)); err == nil || strings.Contains(shell, "fish") {
		os.MkdirAll(filepath.Dir(fishConfig), 0755)
		if appendIfNotPresent(fishConfig, `just --completion fish | source`, "# just shell completion") {
			fmt.Printf("✔ Shell autocompletion enabled in %s\n", fishConfig)
			installedAny = true
		}
	}

	// PowerShell profiles (Windows and PowerShell Core on Unix)
	psScript := `if (Get-Command just -ErrorAction SilentlyContinue) { just --completion powershell | Out-String | Invoke-Expression }`
	var psProfiles []string
	if runtime.GOOS == "windows" {
		psProfiles = append(psProfiles,
			filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1"),
			filepath.Join(home, "Documents", "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1"),
		)
	} else {
		psProfiles = append(psProfiles,
			filepath.Join(home, ".config", "powershell", "Microsoft.PowerShell_profile.ps1"),
		)
	}

	for _, psProfile := range psProfiles {
		parentDir := filepath.Dir(psProfile)
		shouldInstall := false
		if _, err := os.Stat(psProfile); err == nil {
			shouldInstall = true
		} else if _, err := os.Stat(parentDir); err == nil {
			shouldInstall = true
		} else if runtime.GOOS == "windows" {
			if strings.Contains(psProfile, "WindowsPowerShell") {
				if _, err := exec.LookPath("powershell"); err == nil {
					shouldInstall = true
				}
			} else if strings.Contains(psProfile, "PowerShell") {
				if _, err := exec.LookPath("pwsh"); err == nil {
					shouldInstall = true
				}
			}
		}

		if shouldInstall {
			if appendIfNotPresent(psProfile, psScript, "# just shell completion") {
				fmt.Printf("✔ Shell autocompletion enabled in %s\n", psProfile)
				installedAny = true
			}
		}
	}

	if installedAny {
		fmt.Println("\nTo activate Tab autocompletion, restart your terminal or run:")
		if runtime.GOOS == "windows" {
			fmt.Println("  . $PROFILE         # for PowerShell")
		} else {
			fmt.Println("  source ~/.bashrc   # for Bash (Ubuntu/Linux)")
			fmt.Println("  source ~/.zshrc    # for Zsh (macOS)")
		}
	} else {
		fmt.Println("Autocompletion is already configured in your shell rc files.")
	}
}
