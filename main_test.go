package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestConfigLoadSave(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "just.json")

	// Test loading nonexistent file returns empty config
	cfg, err := loadConfig(configPath)
	if err != nil {
		t.Fatalf("expected no error for nonexistent file, got: %v", err)
	}
	if len(cfg.Commands) != 0 {
		t.Fatalf("expected 0 commands, got: %d", len(cfg.Commands))
	}

	// Test saving config
	sampleCmds := []CommandInfo{
		{
			Title:       "build",
			Command:     "go build -o app",
			Description: "Compile the application",
			Directory:   "/tmp",
		},
		{
			Title:       "test",
			Command:     "go test ./...",
			Description: "Run test suite",
			Directory:   "",
		},
	}
	cfg.Commands = sampleCmds
	if err := saveConfig(configPath, cfg); err != nil {
		t.Fatalf("failed to save config: %v", err)
	}

	// Test loading saved config
	loadedCfg, err := loadConfig(configPath)
	if err != nil {
		t.Fatalf("failed to load saved config: %v", err)
	}
	if len(loadedCfg.Commands) != 2 {
		t.Fatalf("expected 2 commands, got: %d", len(loadedCfg.Commands))
	}
	if loadedCfg.Commands[0].Title != "build" || loadedCfg.Commands[1].Title != "test" {
		t.Fatalf("unexpected commands in loaded config: %+v", loadedCfg.Commands)
	}

	// Second save should create backup of previous valid config
	firstData, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("failed reading initial config: %v", err)
	}
	loadedCfg.Upsert(CommandInfo{Title: "run", Command: "go run .", Description: "Run app"})
	if err := saveConfig(configPath, loadedCfg); err != nil {
		t.Fatalf("failed saving updated config: %v", err)
	}
	bakData, err := os.ReadFile(configPath + ".bak")
	if err != nil {
		t.Fatalf("expected backup file just.json.bak: %v", err)
	}
	if string(bakData) != string(firstData) {
		t.Fatalf("backup contents do not match previous config")
	}

	// Legacy {"commands":null} format must still load cleanly
	legacyPath := filepath.Join(tempDir, "legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{"commands":null}`), 0600); err != nil {
		t.Fatal(err)
	}
	legacyCfg, err := loadConfig(legacyPath)
	if err != nil || len(legacyCfg.Commands) != 0 {
		t.Fatalf("expected legacy null commands to load empty, got %+v, err=%v", legacyCfg, err)
	}

	// Missing commands key must fail
	missingPath := filepath.Join(tempDir, "missing.json")
	if err := os.WriteFile(missingPath, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(missingPath); err == nil {
		t.Fatal("expected error for missing commands key")
	}
}

func TestConfigValidationAndDeletionRestore(t *testing.T) {
	badConfigs := []Config{
		{Commands: []CommandInfo{{Title: "", Command: "echo hi"}}},
		{Commands: []CommandInfo{{Title: "ok", Command: "   "}}},
		{Commands: []CommandInfo{{Title: "dup", Command: "a"}, {Title: "dup", Command: "b"}}},
	}
	for i, cfg := range badConfigs {
		if err := cfg.Validate(); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}

	cfg := Config{
		Commands: []CommandInfo{
			{Title: "first", Command: "echo 1"},
			{Title: "second", Command: "echo 2"},
		},
	}
	target := cfg.Commands[0]
	del, err := cfg.DeleteAlias("first", &target)
	if err != nil {
		t.Fatalf("DeleteAlias failed: %v", err)
	}
	if len(cfg.Commands) != 1 || cfg.Commands[0].Title != "second" {
		t.Fatalf("unexpected commands after delete: %+v", cfg.Commands)
	}
	if err := del.Restore(&cfg); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if len(cfg.Commands) != 2 || cfg.Commands[0].Title != "first" {
		t.Fatalf("unexpected commands after restore: %+v", cfg.Commands)
	}

	// Restore refuses to overwrite a reused alias
	if err := del.Restore(&cfg); err == nil {
		t.Fatal("expected restore error when alias already exists")
	}
}

func TestCommandEditLogic(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "just.json")

	cfg := Config{
		Commands: []CommandInfo{
			{
				Title:       "deploy",
				Command:     "docker compose up -d",
				Description: "Starts containers",
				Directory:   "/var/www",
			},
			{
				Title:       "logs",
				Command:     "docker compose logs -f",
				Description: "Tail logs",
				Directory:   "/var/www",
			},
		},
	}

	if err := saveConfig(configPath, cfg); err != nil {
		t.Fatalf("failed to save initial config: %v", err)
	}

	loaded, err := loadConfig(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	updated := CommandInfo{
		Title:       "deploy-prod",
		Command:     "docker compose -f prod.yml up -d",
		Description: "Production deployment",
		Directory:   "/var/www/prod",
	}
	if err := loaded.Edit("deploy", updated); err != nil {
		t.Fatalf("Edit failed: %v", err)
	}
	if err := saveConfig(configPath, loaded); err != nil {
		t.Fatalf("failed to save edited config: %v", err)
	}

	updatedCfg, err := loadConfig(configPath)
	if err != nil {
		t.Fatalf("failed to reload config: %v", err)
	}
	if len(updatedCfg.Commands) != 2 {
		t.Fatalf("expected 2 commands after edit, got %d", len(updatedCfg.Commands))
	}
	if _, ok := updatedCfg.Lookup("deploy"); ok {
		t.Fatalf("old title deploy should no longer exist")
	}
	editedCmd, ok := updatedCfg.Lookup("deploy-prod")
	if !ok {
		t.Fatalf("edited command deploy-prod not found")
	}
	if editedCmd != updated {
		t.Errorf("expected %+v, got %+v", updated, editedCmd)
	}
}

func TestInitialModel(t *testing.T) {
	m := initialModel()
	if m.state != stateMenu {
		t.Errorf("expected initial state stateMenu (%d), got %d", stateMenu, m.state)
	}

	expectedChoices := []string{"Search Commands", "Add Command", "Edit Command", "List Commands", "Delete Command", "Check for Updates", "Exit"}
	if len(m.choices) != len(expectedChoices) {
		t.Fatalf("expected %d choices, got %d", len(expectedChoices), len(m.choices))
	}
	for i, ch := range expectedChoices {
		if m.choices[i] != ch {
			t.Errorf("choice %d expected %q, got %q", i, ch, m.choices[i])
		}
	}
}

func TestStartEditing(t *testing.T) {
	m := initialModel()
	cmd := CommandInfo{
		Title:       "myalias",
		Command:     "npm start",
		Description: "Run dev server",
		Directory:   "/projects/frontend",
	}

	updatedModel, _ := m.startEditing(cmd)
	if updatedModel.state != stateEditDirectoryInput {
		t.Errorf("expected state stateEditDirectoryInput, got %d", updatedModel.state)
	}
	if updatedModel.editingOriginalTitle != "myalias" {
		t.Errorf("expected editingOriginalTitle 'myalias', got %q", updatedModel.editingOriginalTitle)
	}
	if updatedModel.editDirectory != "/projects/frontend" {
		t.Errorf("expected editDirectory '/projects/frontend', got %q", updatedModel.editDirectory)
	}
	if updatedModel.editCommand != "npm start" {
		t.Errorf("expected editCommand 'npm start', got %q", updatedModel.editCommand)
	}
	if updatedModel.editTitle != "myalias" {
		t.Errorf("expected editTitle 'myalias', got %q", updatedModel.editTitle)
	}
	if updatedModel.editDesc != "Run dev server" {
		t.Errorf("expected editDesc 'Run dev server', got %q", updatedModel.editDesc)
	}
	if updatedModel.textInput.Value() != "/projects/frontend" {
		t.Errorf("expected textInput pre-filled with directory, got %q", updatedModel.textInput.Value())
	}
}

func TestTUIDeleteConfirmationAndUndo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	path, err := getGlobalConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Commands: []CommandInfo{
			{Title: "alpha", Command: "echo alpha"},
			{Title: "beta", Command: "echo beta"},
		},
	}
	if err := saveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}

	m := initialModel()
	m.state = stateList
	m.listMode = modeList
	m.commands = cfg.SortedCommands()

	// Press 'd' to open confirmation
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = res.(model)
	if m.state != stateConfirmDelete {
		t.Fatalf("expected stateConfirmDelete, got %v", m.state)
	}
	if !strings.Contains(m.View(), "alpha") {
		t.Errorf("expected confirmation view to name 'alpha'")
	}

	// Cancel with 'n'
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = res.(model)
	if m.state != stateList || len(m.commands) != 2 {
		t.Fatalf("expected cancel to keep commands intact, state=%v len=%d", m.state, len(m.commands))
	}

	// Delete with 'x' then 'y'
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = res.(model)
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = res.(model)
	if m.err != nil {
		t.Fatalf("unexpected error deleting: %v", m.err)
	}
	if len(m.commands) != 1 || m.commands[0].Title != "beta" {
		t.Fatalf("expected only beta left, got %+v", m.commands)
	}

	// Undo with 'u'
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	m = res.(model)
	if m.err != nil {
		t.Fatalf("unexpected error undoing: %v", m.err)
	}
	if len(m.commands) != 2 || m.commands[0].Title != "alpha" {
		t.Fatalf("expected alpha restored, got %+v", m.commands)
	}
	if m.lastDelete != nil {
		t.Errorf("expected lastDelete cleared after undo")
	}
}

func TestTUIUpdateFlow(t *testing.T) {
	// Test checking -> available -> installing -> done
	m := initialModel()
	m.updateCheckFn = func(cur string) (string, error) { return "v9.9.9", nil }
	m.updateInstallFn = func(cur string) (string, error) { return "v9.9.9", nil }

	// Move cursor to "Check for Updates"
	for i, c := range m.choices {
		if c == "Check for Updates" {
			m.cursor = i
		}
	}
	res, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(model)
	if m.state != stateUpdate || m.updateStatus != "checking" || cmd == nil {
		t.Fatalf("expected checking state with async cmd, got state=%v status=%q cmd=%v", m.state, m.updateStatus, cmd)
	}

	checkMsg := cmd()
	res, _ = m.Update(checkMsg)
	m = res.(model)
	if m.updateStatus != "available" || m.updateTag != "v9.9.9" {
		t.Fatalf("expected available v9.9.9, got status=%q tag=%q", m.updateStatus, m.updateTag)
	}
	if !strings.Contains(m.View(), "v9.9.9") {
		t.Errorf("expected update view to show v9.9.9")
	}

	res, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = res.(model)
	if m.updateStatus != "installing" || cmd == nil {
		t.Fatalf("expected installing state with cmd, got status=%q", m.updateStatus)
	}

	installMsg := cmd()
	res, _ = m.Update(installMsg)
	m = res.(model)
	if m.updateStatus != "done" || !strings.Contains(m.View(), "Restart just") {
		t.Fatalf("expected done state, got status=%q view=%q", m.updateStatus, m.View())
	}

	// Return to menu
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(model)
	if m.state != stateMenu {
		t.Fatalf("expected stateMenu, got %v", m.state)
	}

	// Up-to-date case
	m.state = stateUpdate
	m.updateStatus = "checking"
	res, _ = m.Update(updateCheckMsg{tag: ""})
	m = res.(model)
	if m.updateStatus != "upToDate" || !strings.Contains(m.View(), "up to date") {
		t.Fatalf("expected upToDate, got status=%q", m.updateStatus)
	}
}

func makeManyCommands(n int) []CommandInfo {
	cmds := make([]CommandInfo, n)
	for i := 0; i < n; i++ {
		title := "cmd-" + strings.Repeat("0", 2-len(itoa(i))) + itoa(i)
		cmds[i] = CommandInfo{
			Title:       title,
			Command:     "echo " + title,
			Description: "Sample command number " + itoa(i),
			Directory:   "/tmp/" + title,
		}
	}
	return cmds
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func TestTUIViewFitsViewportHeight(t *testing.T) {
	cmds := makeManyCommands(50)
	for _, height := range []int{20, 14} {
		states := []struct {
			name  string
			setup func(*model)
		}{
			{"menu", func(m *model) { m.state = stateMenu }},
			{"list", func(m *model) { m.state = stateList; m.listMode = modeList; m.listCursor = 25 }},
			{"help", func(m *model) { m.state = stateHelp; m.prevState = stateMenu; m.helpScroll = 0 }},
			{"addCommand", func(m *model) { m.state = stateAddCommandInput; m.savePath = "/tmp/project" }},
			{"update", func(m *model) { m.state = stateUpdate; m.updateStatus = "available"; m.updateTag = "v9.9.9"; m.updateMsg = "Update available: v0.1.7 -> v9.9.9" }},
			{"search", func(m *model) { m.startSearch() }},
		}
		for _, tc := range states {
			m := initialModel()
			m.width = 80
			m.height = height
			m.commands = cmds
			tc.setup(&m)
			out := m.View()
			lines := len(strings.Split(out, "\n"))
			if lines > height {
				t.Errorf("%s at 80x%d rendered %d lines (exceeds viewport height %d)", tc.name, height, lines, height)
			}
			if tc.name == "menu" && !strings.Contains(out, "A lightweight TUI-based command container & runner.") {
				t.Errorf("menu at 80x%d missing app description", height)
			}
			if tc.name == "search" {
				if !strings.Contains(out, "JUST") || !strings.Contains(out, "Command") || !strings.Contains(out, "Directory") {
					t.Errorf("search at 80x%d missing unified header or preview labels:\n%s", height, out)
				}
			}
		}
	}
}

func TestTUIListTableScrolling(t *testing.T) {
	m := initialModel()
	m.width = 80
	m.height = 18
	m.state = stateList
	m.listMode = modeList
	m.commands = makeManyCommands(40)

	view := m.View()
	if !strings.Contains(view, "cmd-00") {
		t.Fatalf("expected cmd-00 visible at top of list")
	}
	if !strings.Contains(view, "of 40") {
		t.Fatalf("expected scroll indicator 'of 40' in list view, got:\n%s", view)
	}

	// Jump to end with 'G'
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	m = res.(model)
	if m.listCursor != 39 {
		t.Fatalf("expected cursor at 39 after 'G', got %d", m.listCursor)
	}
	view = m.View()
	if !strings.Contains(view, "cmd-39") {
		t.Fatalf("expected cmd-39 visible after jumping to end")
	}

	// Jump back up with PgUp and Home ('g')
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = res.(model)
	if m.listCursor != 34 {
		t.Fatalf("expected cursor at 34 after PgUp, got %d", m.listCursor)
	}
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = res.(model)
	if m.listCursor != 0 || !strings.Contains(m.View(), "cmd-00") {
		t.Fatalf("expected cursor at 0 and cmd-00 visible after 'g', got %d", m.listCursor)
	}
}

func TestTUIHelpViewportScrolling(t *testing.T) {
	m := initialModel()
	m.width = 80
	m.height = 16

	// Open help with '?'
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = res.(model)
	if m.state != stateHelp || m.prevState != stateMenu {
		t.Fatalf("expected stateHelp from stateMenu, got state=%v prev=%v", m.state, m.prevState)
	}
	helpView := m.View()
	if strings.Contains(helpView, "A lightweight TUI-based command container & runner.") {
		t.Errorf("stateHelp should not duplicate app description:\n%s", helpView)
	}
	if !strings.Contains(helpView, "USAGE") {
		t.Errorf("stateHelp missing USAGE section:\n%s", helpView)
	}
	if strings.Count(helpView, "JUST") != 1 {
		t.Errorf("expected exactly one JUST badge in stateHelp, got %d:\n%s", strings.Count(helpView, "JUST"), helpView)
	}
	if !strings.Contains(helpView, "Lines 1–") {
		t.Fatalf("expected line indicator in help footer, got:\n%s", helpView)
	}

	// Scroll down with 'j' and PgDn
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = res.(model)
	if m.helpScroll != 1 {
		t.Fatalf("expected helpScroll=1 after 'j', got %d", m.helpScroll)
	}
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	m = res.(model)
	if m.helpScroll == 0 {
		t.Fatalf("expected helpScroll>0 after 'G'")
	}
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = res.(model)
	if m.helpScroll != 0 {
		t.Fatalf("expected helpScroll=0 after 'g', got %d", m.helpScroll)
	}

	// Esc returns to previous state
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = res.(model)
	if m.state != stateMenu {
		t.Fatalf("expected return to stateMenu, got %v", m.state)
	}
}

func TestTUICtrlCQuits(t *testing.T) {
	m := initialModel()
	m.state = stateAddCommandInput
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatalf("expected quit cmd on Ctrl+C")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg on Ctrl+C")
	}
}

func TestExpandTilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("unable to get user home dir")
	}

	res := expandTilde("~/Desktop")
	expected := filepath.Join(home, "Desktop")
	if res != expected {
		t.Errorf("expected %q, got %q", expected, res)
	}

	resWindowsSlash := expandTilde(`~\Desktop`)
	if resWindowsSlash != expected {
		t.Errorf("expected %q, got %q", expected, resWindowsSlash)
	}

	resBareTilde := expandTilde("~")
	if resBareTilde != home {
		t.Errorf("expected %q, got %q", home, resBareTilde)
	}

	noTilde := "/var/log"
	if expandTilde(noTilde) != noTilde {
		t.Errorf("expected %q, got %q", noTilde, expandTilde(noTilde))
	}
}

func TestWrapText(t *testing.T) {
	text := "one two three four five"
	lines := wrapText(text, 10)
	if len(lines) == 0 {
		t.Fatal("expected wrapped lines")
	}
	for _, l := range lines {
		if len(l) > 10 {
			t.Errorf("line %q exceeds limit 10", l)
		}
	}
}

func TestPadRight(t *testing.T) {
	padded := padRight("test", 8)
	if len(padded) != 8 {
		t.Errorf("expected length 8, got %d", len(padded))
	}
	if !strings.HasPrefix(padded, "test") {
		t.Errorf("expected prefix 'test', got %q", padded)
	}
}

func TestFormatAliasesCompletion(t *testing.T) {
	cfg := Config{
		Commands: []CommandInfo{
			{
				Title:       "build",
				Command:     "go build",
				Description: "Build binary",
			},
			{
				Title:       "run",
				Command:     "go run main.go",
				Description: "", // empty description should fallback to Command
			},
		},
	}

	out := formatAliasesCompletion(cfg)
	expected := "build\tBuild binary\nrun\tgo run main.go\n"
	if out != expected {
		t.Errorf("expected %q, got %q", expected, out)
	}
}

func TestCompletionScripts(t *testing.T) {
	unixFlags := []string{"-s", "--search", "--history", "--favorites", "--recent", "--check-update", "--update"}
	for name, script := range map[string]string{
		"zsh":        zshCompletion,
		"bash":       bashCompletion,
		"powershell": powershellCompletion,
	} {
		for _, flag := range unixFlags {
			if !strings.Contains(script, flag) {
				t.Errorf("%s completion missing flag %q", name, flag)
			}
		}
	}
	fishFlags := []string{"-s s -l search", "-l history", "-l favorites", "-l recent", "-l check-update", "-l update"}
	for _, flag := range fishFlags {
		if !strings.Contains(fishCompletion, flag) {
			t.Errorf("fish completion missing flag %q", flag)
		}
	}
	if !strings.Contains(zshCompletion, "_just_completion") || !strings.Contains(zshCompletion, "compdef") {
		t.Error("zshCompletion missing key definitions")
	}
	if !strings.Contains(bashCompletion, "_just_completion") || !strings.Contains(bashCompletion, "complete -F") {
		t.Error("bashCompletion missing key definitions")
	}
	if !strings.Contains(fishCompletion, "complete -c just") {
		t.Error("fishCompletion missing key definitions")
	}
	if !strings.Contains(powershellCompletion, "Register-ArgumentCompleter") || !strings.Contains(powershellCompletion, "CompletionResult") {
		t.Error("powershellCompletion missing key definitions")
	}
}
