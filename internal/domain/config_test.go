package domain_test

import (
	"path/filepath"
	"testing"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
)

func TestCommandEditLogic(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "just.json")

	cfg := domain.Config{
		Commands: []domain.CommandInfo{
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

	if err := storage.Save(configPath, cfg); err != nil {
		t.Fatalf("failed to save initial config: %v", err)
	}

	// Simulate editing "deploy" -> rename alias to "deploy-prod", update command and description
	loaded, err := storage.Load(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	origTitle := "deploy"
	newTitle := "deploy-prod"
	newCommand := "docker compose -f prod.yml up -d"
	newDesc := "Production deployment"
	newDir := "/var/www/prod"

	if err := loaded.Edit(origTitle, domain.CommandInfo{
		Title:       newTitle,
		Command:     newCommand,
		Description: newDesc,
		Directory:   newDir,
	}); err != nil {
		t.Fatalf("original command %s not found for edit", origTitle)
	}

	if err := storage.Save(configPath, loaded); err != nil {
		t.Fatalf("failed to save edited config: %v", err)
	}

	// Verify persistence of edited command
	updatedCfg, err := storage.Load(configPath)
	if err != nil {
		t.Fatalf("failed to reload config: %v", err)
	}

	if len(updatedCfg.Commands) != 2 {
		t.Fatalf("expected 2 commands after edit, got %d", len(updatedCfg.Commands))
	}

	var editedCmd *domain.CommandInfo
	for _, cmd := range updatedCfg.Commands {
		if cmd.Title == newTitle {
			c := cmd
			editedCmd = &c
		}
		if cmd.Title == origTitle {
			t.Fatalf("old title %s should no longer exist", origTitle)
		}
	}

	if editedCmd == nil {
		t.Fatalf("edited command with title %s not found", newTitle)
	}
	if editedCmd.Command != newCommand {
		t.Errorf("expected command %q, got %q", newCommand, editedCmd.Command)
	}
	if editedCmd.Description != newDesc {
		t.Errorf("expected desc %q, got %q", newDesc, editedCmd.Description)
	}
	if editedCmd.Directory != newDir {
		t.Errorf("expected dir %q, got %q", newDir, editedCmd.Directory)
	}
}
