package completion

import (
	"strings"
	"testing"

	"github.com/SavNico/just/internal/domain"
)

func TestFormatAliasesCompletion(t *testing.T) {
	cfg := domain.Config{
		Commands: []domain.CommandInfo{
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

	out := Aliases(cfg)
	expected := "build\tBuild binary\nrun\tgo run main.go\n"
	if out != expected {
		t.Errorf("expected %q, got %q", expected, out)
	}
}

func TestCompletionScripts(t *testing.T) {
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
