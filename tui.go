package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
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

// TUI Model definition
type listMode int

const (
	modeList listMode = iota
	modeDelete
	modeEdit
	modeSearch
)

type sessionState int

const (
	stateMenu sessionState = iota
	stateList
	stateConfirmDelete
	stateSearch
	stateUpdate
	stateHelp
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

type updateCheckMsg struct {
	tag string
	err error
}

type updateInstallMsg struct {
	tag string
	err error
}

type model struct {
	state         sessionState
	listMode      listMode
	choices       []string
	cursor        int
	saveLocCursor int
	listCursor    int
	commands      []CommandInfo
	lastDelete    *Deletion
	commandToRun  string
	width         int
	height        int

	// Search palette state
	search palette

	// Help viewport state
	prevState  sessionState
	helpScroll int

	// In-TUI update state
	updateStatus    string
	updateTag       string
	updateMsg       string
	updateCheckFn   func(string) (string, error)
	updateInstallFn func(string) (string, error)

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
		state:           stateMenu,
		listMode:        modeList,
		choices:         []string{"Search Commands", "Add Command", "Edit Command", "List Commands", "Delete Command", "Check for Updates", "Exit"},
		cursor:          0,
		listCursor:      0,
		commands:        []CommandInfo{},
		commandToRun:    "",
		width:           80,
		height:          24,
		textInput:       ti,
		err:             nil,
		updateCheckFn:   checkUpdate,
		updateInstallFn: applyUpdate,
	}
}

func (m model) Init() tea.Cmd {
	if m.state == stateUpdate {
		return m.checkUpdateCmd()
	}
	return textinput.Blink
}

func (m model) checkUpdateCmd() tea.Cmd {
	fn := m.updateCheckFn
	if fn == nil {
		fn = checkUpdate
	}
	return func() tea.Msg {
		tag, err := fn(version)
		return updateCheckMsg{tag: tag, err: err}
	}
}

func (m model) installUpdateCmd() tea.Cmd {
	fn := m.updateInstallFn
	if fn == nil {
		fn = applyUpdate
	}
	return func() tea.Msg {
		tag, err := fn(version)
		return updateInstallMsg{tag: tag, err: err}
	}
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

func (m *model) applyDeletion(undo bool) error {
	globalPath, err := getGlobalConfigPath()
	if err != nil {
		return err
	}
	cfg, err := loadConfig(globalPath)
	if err != nil {
		return err
	}
	var nextDelete *Deletion
	if undo {
		if m.lastDelete == nil {
			return nil
		}
		if err := m.lastDelete.Restore(&cfg); err != nil {
			return err
		}
	} else {
		if m.listCursor < 0 || m.listCursor >= len(m.commands) {
			return nil
		}
		target := m.commands[m.listCursor]
		nextDelete, err = cfg.DeleteAlias(target.Title, &target)
		if err != nil {
			return err
		}
	}
	if err := saveConfig(globalPath, cfg); err != nil {
		return err
	}
	m.lastDelete = nextDelete
	m.commands = cfg.SortedCommands()
	if m.listCursor >= len(m.commands) {
		m.listCursor = max(0, len(m.commands)-1)
	}
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	// Allow quitting cleanly from any screen with Ctrl+C
	if key, ok := msg.(tea.KeyMsg); ok && key.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}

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
	case updateCheckMsg:
		if m.state != stateUpdate {
			return m, nil
		}
		if msg.err != nil {
			m.updateStatus = "error"
			m.updateMsg = msg.err.Error()
		} else if msg.tag == "" {
			m.updateStatus = "upToDate"
			m.updateTag = ""
			m.updateMsg = fmt.Sprintf("just %s is up to date.", version)
		} else {
			m.updateStatus = "available"
			m.updateTag = msg.tag
			m.updateMsg = fmt.Sprintf("Update available: v%s -> %s", version, msg.tag)
		}
		return m, nil
	case updateInstallMsg:
		if m.state != stateUpdate {
			return m, nil
		}
		if msg.err != nil {
			m.updateStatus = "error"
			m.updateMsg = msg.err.Error()
		} else {
			m.updateStatus = "done"
			m.updateTag = msg.tag
			m.updateMsg = fmt.Sprintf("Updated just from v%s to %s. Restart just to use the new version.", version, msg.tag)
		}
		return m, nil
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
			case "?":
				m.prevState = stateMenu
				m.helpScroll = 0
				m.state = stateHelp
				return m, nil
			case "q":
				return m, tea.Quit
			case "/":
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
				m.commands = cfg.SortedCommands()
				m.startSearch()
				return m, textinput.Blink
			case "enter":
				selected := m.choices[m.cursor]
				switch selected {
				case "Exit":
					return m, tea.Quit
				case "Check for Updates":
					m.state = stateUpdate
					m.updateStatus = "checking"
					m.updateTag = ""
					m.updateMsg = "Checking GitHub for the latest release..."
					return m, m.checkUpdateCmd()
				case "Add Command":
					m.state = stateAddSaveLocation
					m.saveLocCursor = 0
					return m, nil
				case "Search Commands", "List Commands", "Delete Command", "Edit Command":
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
					m.commands = cfg.SortedCommands()
					if selected == "Search Commands" {
						m.startSearch()
						return m, textinput.Blink
					}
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
					return m, nil
				}
			}
		}

	case stateHelp:
		if key, ok := msg.(tea.KeyMsg); ok {
			viewLines := max(1, m.height-5)
			totalLines := len(strings.Split(getHelpBody(m.width), "\n"))
			maxScroll := max(0, totalLines-viewLines)
			switch key.String() {
			case "?", "esc", "q":
				m.state = m.prevState
				return m, nil
			case "up", "k":
				m.helpScroll = max(0, m.helpScroll-1)
			case "down", "j":
				m.helpScroll = min(maxScroll, m.helpScroll+1)
			case "pgup", "b":
				m.helpScroll = max(0, m.helpScroll-viewLines)
			case "pgdown", "f", " ":
				m.helpScroll = min(maxScroll, m.helpScroll+viewLines)
			case "home", "g":
				m.helpScroll = 0
			case "end", "G":
				m.helpScroll = maxScroll
			}
			return m, nil
		}

	case stateUpdate:
		if key, ok := msg.(tea.KeyMsg); ok {
			switch m.updateStatus {
			case "available":
				switch key.String() {
				case "enter", "y", "Y":
					m.updateStatus = "installing"
					m.updateMsg = fmt.Sprintf("Downloading and verifying %s...", m.updateTag)
					return m, m.installUpdateCmd()
				case "esc", "n", "N", "q":
					m.state = stateMenu
					return m, nil
				}
			case "upToDate", "done", "error":
				switch key.String() {
				case "enter", "esc", "q":
					m.state = stateMenu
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
			case "pgup":
				m.listCursor = max(0, m.listCursor-5)
			case "pgdown":
				if len(m.commands) > 0 {
					m.listCursor = min(len(m.commands)-1, m.listCursor+5)
				}
			case "home", "g":
				m.listCursor = 0
			case "end", "G":
				if len(m.commands) > 0 {
					m.listCursor = len(m.commands) - 1
				}
			case "?":
				m.prevState = stateList
				m.helpScroll = 0
				m.state = stateHelp
				return m, nil
			case "enter":
				if len(m.commands) > 0 && m.listCursor >= 0 && m.listCursor < len(m.commands) {
					switch m.listMode {
					case modeList:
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
				if len(m.commands) > 0 && m.listCursor >= 0 && m.listCursor < len(m.commands) {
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
				if !ValidAlias(val) {
					return m, nil
				}
				m.newTitle = val
				m.state = stateAddDescInput
				m.textInput.SetValue("")
				m.textInput.Placeholder = "e.g. Starts deployment of containers"
				m.textInput.Prompt = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render("Description ❯ ")
				m.textInput.Focus()
				return m, textinput.Blink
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
				m.newDesc = strings.TrimSpace(m.textInput.Value())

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

				cfg.Upsert(CommandInfo{
					Title:       m.newTitle,
					Command:     m.newCommand,
					Description: m.newDesc,
					Directory:   m.savePath,
				})

				if err := saveConfig(globalPath, cfg); err != nil {
					m.err = err
					return m, nil
				}

				m.commands = cfg.SortedCommands()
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
				if m.fromCLI && m.listMode != modeSearch {
					return m, tea.Quit
				}
				if m.listMode == modeSearch {
					m.state = stateSearch
					m.search.input.Focus()
					return m, textinput.Blink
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
				if !ValidAlias(val) {
					return m, nil
				}
				if val != m.editingOriginalTitle {
					for _, c := range m.commands {
						if c.Title == val {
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
				m.editDesc = strings.TrimSpace(m.textInput.Value())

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

				updated := CommandInfo{
					Title:       m.editTitle,
					Command:     m.editCommand,
					Description: m.editDesc,
					Directory:   m.editDirectory,
				}
				if err := cfg.Edit(m.editingOriginalTitle, updated); err != nil {
					m.err = err
					return m, nil
				}

				if err := saveConfig(globalPath, cfg); err != nil {
					m.err = err
					return m, nil
				}

				m.commands = cfg.SortedCommands()
				m.editSaved = true

				if m.listMode == modeSearch {
					m.filterSearch()
					m.state = stateSearch
					m.search.input.Focus()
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

func renderTUIHeader(width int, section string) string {
	innerWidth := max(20, width-4)
	badge := lipgloss.NewStyle().
		Bold(true).
		Foreground(white).
		Background(purple).
		Padding(0, 1).
		Render("JUST")
	ver := lipgloss.NewStyle().Foreground(gray).Render("v" + version)
	left := badge + " " + ver
	if section != "" {
		left += lipgloss.NewStyle().Foreground(gray).Render(" · ") +
			lipgloss.NewStyle().Foreground(cyan).Bold(true).Render(section)
	}
	rightHint := "? help · Ctrl+C quit"
	if section == "Search" || section == "Help" {
		rightHint = "Esc back · Ctrl+C quit"
	}
	right := lipgloss.NewStyle().Foreground(gray).Render(rightHint)
	gap := innerWidth - lipgloss.Width(left) - lipgloss.Width(right)
	var top string
	if gap >= 2 {
		top = left + strings.Repeat(" ", gap) + right
	} else {
		top = ansi.Truncate(left, innerWidth, "…")
	}
	divider := lipgloss.NewStyle().Foreground(purple).Render(strings.Repeat("─", innerWidth))
	return top + "\n" + divider
}

func menuChoiceDescription(choice string) string {
	switch choice {
	case "Search Commands":
		return "Fuzzy search, preview, copy & favorite (/)"
	case "Add Command":
		return "Save a new command alias"
	case "Edit Command":
		return "Modify an existing command"
	case "List Commands":
		return "Browse & run commands in a table"
	case "Delete Command":
		return "Remove a saved command"
	case "Check for Updates":
		return "Check & install official releases"
	case "Exit":
		return "Quit just (q)"
	default:
		return ""
	}
}

func tuiSectionName(state sessionState, listMode listMode) string {
	switch state {
	case stateMenu:
		return "Menu"
	case stateList:
		switch listMode {
		case modeDelete:
			return "Delete"
		case modeEdit:
			return "Edit"
		default:
			return "Commands"
		}
	case stateConfirmDelete:
		return "Confirm Delete"
	case stateHelp:
		return "Help"
	case stateUpdate:
		return "Updates"
	case stateAddSaveLocation, stateAddPathInput, stateAddCommandInput, stateAddTitleInput, stateAddDescInput:
		return "Add Command"
	case stateEditDirectoryInput, stateEditCommandInput, stateEditTitleInput, stateEditDescInput:
		return "Edit Command"
	default:
		return ""
	}
}

func renderWizardContext(innerWidth int, items ...[2]string) string {
	var parts []string
	for _, it := range items {
		val := strings.TrimSpace(it[1])
		if val == "" {
			val = "(none)"
		}
		parts = append(parts, fmt.Sprintf("%s: %s", it[0], singleLine(val)))
	}
	if len(parts) == 0 {
		return ""
	}
	return lipgloss.NewStyle().Foreground(gray).Render(ansi.Truncate(strings.Join(parts, "  ·  "), innerWidth, "…"))
}

func clampViewHeight(header, content, footer string, height int) string {
	if height <= 0 {
		return lipgloss.JoinVertical(lipgloss.Left, header, content, footer)
	}
	headerLines := strings.Split(header, "\n")
	footerLines := strings.Split(footer, "\n")
	contentLines := strings.Split(content, "\n")
	maxContent := height - len(headerLines) - len(footerLines)
	if maxContent < 0 {
		maxContent = 0
	}
	if len(contentLines) > maxContent {
		contentLines = contentLines[:maxContent]
	}
	all := make([]string, 0, len(headerLines)+len(contentLines)+len(footerLines))
	all = append(all, headerLines...)
	all = append(all, contentLines...)
	all = append(all, footerLines...)
	if len(all) > height {
		all = all[:height]
	}
	return strings.Join(all, "\n")
}

func (m model) View() string {
	if m.err == nil && m.state == stateSearch {
		return m.searchView()
	}

	innerWidth := max(20, m.width-4)
	section := tuiSectionName(m.state, m.listMode)
	if m.err != nil {
		section = "Error"
	}
	headerText := renderTUIHeader(m.width, section)
	headerLine := lipgloss.NewStyle().Bold(true).Foreground(purple)
	footerStyleCopy := lipgloss.NewStyle().Foreground(gray).MarginTop(1)

	var content string
	var footerText string

	if m.err != nil {
		content = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true).Width(innerWidth).Render(fmt.Sprintf("Error: %v", m.err))
		if m.fromCLI {
			footerText = "Press Esc to exit."
		} else {
			footerText = "Press Esc to return to menu."
		}
	} else {
		switch m.state {
		case stateMenu:
			tagline := lipgloss.NewStyle().Foreground(white).Italic(true).Render("A lightweight TUI-based command container & runner.")
			lines := []string{ansi.Truncate(tagline, innerWidth, "…")}
			if m.height == 0 || m.height >= 17 {
				sub := lipgloss.NewStyle().Foreground(gray).Render("Organize, search, and run your shell snippets from anywhere with aliases.")
				lines = append(lines, ansi.Truncate(sub, innerWidth, "…"), "")
			}
			lines = append(lines, headerLine.Render("MENU SELECTION:"))
			const labelCol = 20
			for i, choice := range m.choices {
				desc := menuChoiceDescription(choice)
				prefix := "    "
				label := padRight(choice, labelCol)
				var row string
				if i == m.cursor {
					prefix = "  ❯ "
					row = lipgloss.NewStyle().Foreground(cyan).Bold(true).Render(prefix+label) +
						lipgloss.NewStyle().Foreground(white).Render(desc)
				} else {
					row = lipgloss.NewStyle().Foreground(gray).Render(prefix + label + desc)
				}
				lines = append(lines, ansi.Truncate(row, innerWidth, "…"))
			}
			content = strings.Join(lines, "\n")
			footerText = "↑/↓ move · Enter select · / search · ? help · q quit"

		case stateHelp:
			allHelpLines := strings.Split(getHelpBody(m.width), "\n")
			viewLines := max(1, m.height-5)
			maxScroll := max(0, len(allHelpLines)-viewLines)
			scroll := min(max(0, m.helpScroll), maxScroll)
			end := min(len(allHelpLines), scroll+viewLines)
			content = strings.Join(allHelpLines[scroll:end], "\n")
			footerText = fmt.Sprintf("Lines %d–%d of %d · ↑/↓ PgUp/PgDn g/G scroll · ?/Esc back", scroll+1, end, len(allHelpLines))

		case stateUpdate:
			title := headerLine.Render("CHECK FOR UPDATES:")
			msgStyle := lipgloss.NewStyle().Foreground(white).Width(innerWidth)
			switch m.updateStatus {
			case "checking":
				content = lipgloss.JoinVertical(lipgloss.Left, title, msgStyle.Render(m.updateMsg))
				footerText = "Please wait..."
			case "installing":
				content = lipgloss.JoinVertical(lipgloss.Left, title, msgStyle.Render(m.updateMsg))
				footerText = "Installing verified release. Please wait..."
			case "available":
				content = lipgloss.JoinVertical(
					lipgloss.Left,
					title,
					lipgloss.NewStyle().Foreground(cyan).Bold(true).Width(innerWidth).Render(m.updateMsg),
				)
				footerText = "Enter or 'y' to install · Esc or 'n' to return"
			case "error":
				content = lipgloss.JoinVertical(
					lipgloss.Left,
					title,
					lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true).Width(innerWidth).Render("Update failed: "+m.updateMsg),
				)
				footerText = "Enter or Esc to return to menu."
			default: // upToDate, done
				content = lipgloss.JoinVertical(
					lipgloss.Left,
					title,
					lipgloss.NewStyle().Foreground(cyan).Bold(true).Width(innerWidth).Render(m.updateMsg),
				)
				footerText = "Enter or Esc to return to menu."
			}

		case stateList:
			maxBodyLines := 0
			if m.height > 0 {
				// Reserve: header(2) + section(1) + table chrome(4) + footer(2)
				maxBodyLines = max(1, m.height-9)
			}
			tableStr, scrollInfo := renderCommandsTableWindow(m.commands, m.listCursor, m.width, maxBodyLines)
			var listTitle string
			switch m.listMode {
			case modeList:
				listTitle = "REGISTERED COMMANDS (Enter to run)"
			case modeDelete:
				listTitle = "DELETE COMMAND (Enter to delete)"
			default:
				listTitle = "EDIT COMMAND (Enter to edit)"
			}
			headerRow := headerLine.Render(listTitle)
			if scrollInfo != "" {
				headerRow += "  " + lipgloss.NewStyle().Foreground(gray).Render(scrollInfo)
			}
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				ansi.Truncate(headerRow, innerWidth, "…"),
				tableStr,
			)
			undoHint := ""
			if m.lastDelete != nil {
				undoHint = " · u undo"
			}
			switch m.listMode {
			case modeList:
				footerText = fmt.Sprintf("↑/↓ PgUp/PgDn · Enter run · e edit · d/x del%s · Esc back", undoHint)
			case modeDelete:
				footerText = fmt.Sprintf("↑/↓ PgUp/PgDn · Enter/d/x del%s · Esc back", undoHint)
			default:
				footerText = fmt.Sprintf("↑/↓ PgUp/PgDn · Enter/e edit · d/x del%s · Esc back", undoHint)
			}

		case stateConfirmDelete:
			alias := ""
			if m.listCursor >= 0 && m.listCursor < len(m.commands) {
				alias = singleLine(m.commands[m.listCursor].Title)
			}
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("CONFIRM DELETE:"),
				fmt.Sprintf("Delete command '%s'?", alias),
			)
			footerText = "'y' confirm deletion · 'n' or Esc cancel"

		case stateAddSaveLocation:
			lines := []string{
				headerLine.Render("ADD COMMAND (Step 1/4: Execution Location)"),
				"Where should this command run from?",
			}
			options := []string{"Current Directory (pwd)", "Write Manually (specify path)", "No Path (runs where 'just' is executed)"}
			for i, opt := range options {
				if i == m.saveLocCursor {
					lines = append(lines, lipgloss.NewStyle().Foreground(cyan).Bold(true).Render(fmt.Sprintf("  ❯ %s", opt)))
				} else {
					lines = append(lines, lipgloss.NewStyle().Foreground(gray).Render(fmt.Sprintf("    %s", opt)))
				}
			}
			content = strings.Join(lines, "\n")
			footerText = "↑/↓ choose · Enter confirm · Esc cancel"

		case stateAddPathInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("ADD COMMAND (Step 1/4: Directory Path)"),
				"Enter the directory path where this command should run (e.g. ~/Desktop):",
				m.textInput.View(),
			)
			footerText = "Enter confirm · Esc back"

		case stateAddCommandInput:
			ctx := renderWizardContext(innerWidth, [2]string{"Dir", m.savePath})
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("ADD COMMAND (Step 2/4: Command)"),
				ctx,
				"Type the command you want to add:",
				m.textInput.View(),
			)
			footerText = "Enter confirm · Esc back"

		case stateAddTitleInput:
			ctx := renderWizardContext(innerWidth, [2]string{"Dir", m.savePath}, [2]string{"Cmd", m.newCommand})
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("ADD COMMAND (Step 3/4: Alias)"),
				ctx,
				"Type an alias for this command (no spaces allowed):",
				m.textInput.View(),
			)
			footerText = "Enter confirm · Esc back"

		case stateAddDescInput:
			ctx := renderWizardContext(innerWidth, [2]string{"Dir", m.savePath}, [2]string{"Cmd", m.newCommand}, [2]string{"Alias", m.newTitle})
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("ADD COMMAND (Step 4/4: Description)"),
				ctx,
				"Type a short description of what this command does:",
				m.textInput.View(),
			)
			footerText = "Enter save · Esc back"

		case stateEditDirectoryInput:
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("EDIT COMMAND (Step 1/4: Directory Path)"),
				"Enter directory path (leave empty for none):",
				m.textInput.View(),
			)
			footerText = "Enter confirm · Esc cancel"

		case stateEditCommandInput:
			ctx := renderWizardContext(innerWidth, [2]string{"Dir", m.editDirectory})
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("EDIT COMMAND (Step 2/4: Command)"),
				ctx,
				"Edit the command to execute:",
				m.textInput.View(),
			)
			footerText = "Enter confirm · Esc back"

		case stateEditTitleInput:
			ctx := renderWizardContext(innerWidth, [2]string{"Dir", m.editDirectory}, [2]string{"Cmd", m.editCommand})
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("EDIT COMMAND (Step 3/4: Alias)"),
				ctx,
				"Edit alias for this command (no spaces allowed):",
				m.textInput.View(),
			)
			footerText = "Enter confirm · Esc back"

		case stateEditDescInput:
			ctx := renderWizardContext(innerWidth, [2]string{"Dir", m.editDirectory}, [2]string{"Cmd", m.editCommand}, [2]string{"Alias", m.editTitle})
			content = lipgloss.JoinVertical(
				lipgloss.Left,
				headerLine.Render("EDIT COMMAND (Step 4/4: Description)"),
				ctx,
				"Edit description of what this command does:",
				m.textInput.View(),
			)
			footerText = "Enter save · Esc back"
		}
	}

	footer := footerStyleCopy.Render(ansi.Truncate(footerText, innerWidth, "…"))
	tuiOutput := clampViewHeight(headerText, content, footer, m.height)
	return lipgloss.NewStyle().MarginLeft(2).Render(tuiOutput)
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
	return renderCommandsTable(cfg.SortedCommands(), selectedIdx, termWidth), nil
}

func renderCommandsTable(commands []CommandInfo, selectedIdx int, termWidth int) string {
	table, _ := renderCommandsTableWindow(commands, selectedIdx, termWidth, 0)
	return table
}

func renderCommandsTableWindow(commands []CommandInfo, selectedIdx int, termWidth int, maxBodyLines int) (string, string) {
	if len(commands) == 0 {
		return "No commands registered yet.", ""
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

	// Pre-render lines per command row so windowing measures exact visual height
	rowLines := make([][]string, len(commands))
	for idx, cmd := range commands {
		titleLines := wrapText(cmd.Title, wTitle)
		cmdLines := wrapText(cmd.Command, wCmd)
		descLines := wrapText(cmd.Description, wDesc)
		dirVal := cmd.Directory
		if dirVal == "" {
			dirVal = "-"
		}
		dirLines := wrapText(dirVal, wDir)

		maxLines := max(len(titleLines), len(cmdLines), len(descLines), len(dirLines))
		lines := make([]string, maxLines)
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

			lines[i] = fmt.Sprintf("%s %s %s %s %s %s %s %s %s",
				borderStyle.Render("│"),
				tCell,
				borderStyle.Render("│"),
				cCell,
				borderStyle.Render("│"),
				dCell,
				borderStyle.Render("│"),
				rCell,
				borderStyle.Render("│"),
			)
		}
		rowLines[idx] = lines
	}

	startIdx, endIdx := 0, len(commands)-1
	if maxBodyLines > 0 {
		anchor := selectedIdx
		if anchor < 0 {
			anchor = 0
		}
		if anchor >= len(commands) {
			anchor = len(commands) - 1
		}
		startIdx, endIdx = anchor, anchor
		used := len(rowLines[anchor])
		for used < maxBodyLines {
			expanded := false
			if endIdx+1 < len(commands) && used+len(rowLines[endIdx+1]) <= maxBodyLines {
				endIdx++
				used += len(rowLines[endIdx])
				expanded = true
			}
			if startIdx-1 >= 0 && used+len(rowLines[startIdx-1]) <= maxBodyLines {
				startIdx--
				used += len(rowLines[startIdx])
				expanded = true
			}
			if !expanded {
				break
			}
		}
	}

	var sb strings.Builder
	sb.WriteString(topBorder)
	sb.WriteString("\n")
	sb.WriteString(headerRow)
	sb.WriteString("\n")
	sb.WriteString(midBorder)
	sb.WriteString("\n")

	emitted := 0
	for idx := startIdx; idx <= endIdx; idx++ {
		for _, line := range rowLines[idx] {
			if maxBodyLines > 0 && emitted >= maxBodyLines {
				break
			}
			sb.WriteString(line)
			sb.WriteString("\n")
			emitted++
		}
	}
	sb.WriteString(botBorder)

	info := ""
	if maxBodyLines > 0 && (startIdx > 0 || endIdx < len(commands)-1) {
		var arrows string
		if startIdx > 0 {
			arrows += "▲"
		}
		if endIdx < len(commands)-1 {
			arrows += "▼"
		}
		info = fmt.Sprintf("Showing %d–%d of %d %s", startIdx+1, endIdx+1, len(commands), arrows)
	}
	return sb.String(), info
}
