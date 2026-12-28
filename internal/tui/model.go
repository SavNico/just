package tui

import (
	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Run returns the alias selected for execution, or "" when exiting the menu.
func Run() (string, error) {
	return run(initialModel())
}

// Search opens the palette directly, without returning to the menu on Esc.
func Search() (string, error) {
	_, cfg, err := storage.LoadGlobal()
	if err != nil {
		return "", err
	}
	m := initialModel()
	m.fromCLI = true
	m.showCommands(cfg)
	m.startSearch()
	return run(m)
}

func run(m model) (string, error) {
	final, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return "", err
	}
	if fm, ok := final.(model); ok {
		return fm.commandToRun, nil
	}
	return "", nil
}

// Edit returns the saved alias, or "" if the edit was cancelled.
func Edit(cfg domain.Config, command domain.CommandInfo) (string, error) {
	m := initialModel()
	m.fromCLI = true
	m.commands = cfg.Commands
	m, _ = m.startEditing(command)
	final, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return "", err
	}
	if fm, ok := final.(model); ok && fm.editSaved {
		return fm.editTitle, nil
	}
	return "", nil
}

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
	stateSearch
	stateConfirmDelete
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
	commands      []domain.CommandInfo
	lastDelete    *domain.Deletion
	commandToRun  string
	width         int
	height        int
	search        palette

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
		choices:      []string{"Add Command", "Edit Command", "List Commands", "Delete Command", "Search Commands", "Exit"},
		cursor:       0,
		listCursor:   0,
		commands:     []domain.CommandInfo{},
		commandToRun: "",
		width:        80,
		height:       24,
		textInput:    ti,
		err:          nil,
	}
}

func (m model) Init() tea.Cmd {
	return textinput.Blink
}

func (m model) startEditing(cmd domain.CommandInfo) (model, tea.Cmd) {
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

func (m *model) showCommands(cfg domain.Config) {
	m.commands = cfg.SortedCommands()
	m.listCursor = max(0, min(m.listCursor, len(m.commands)-1))
}

// Merge only the selected change into the current file, never a stale list.
func (m *model) applyDeletion(undo bool) error {
	path, cfg, err := storage.LoadGlobal()
	if err != nil {
		return err
	}
	var removed *domain.Deletion
	if undo {
		err = m.lastDelete.Restore(&cfg)
	} else {
		selected := m.commands[m.listCursor]
		removed, err = cfg.DeleteAlias(selected.Title, &selected)
	}
	if err != nil {
		return err
	}
	if err := storage.Save(path, cfg); err != nil {
		return err
	}
	m.lastDelete = removed
	m.showCommands(cfg)
	return nil
}
