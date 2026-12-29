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

func TestSearchCompletion(t *testing.T) {
	for _, tt := range []struct{ shell, short, long, list string }{
		{"zsh", "'-s:", "'--search:", "'--list:"},
		{"bash", " -s ", " --search ", " --list "},
		{"fish", "-s s ", "-l search ", "-l list "},
		{"powershell", "'-s'", "'--search'", "'--list'"},
	} {
		t.Run(tt.shell, func(t *testing.T) {
			script, err := Script(tt.shell)
			if err != nil || !strings.Contains(script, tt.short) || !strings.Contains(script, tt.long) || !strings.Contains(script, tt.list) {
				t.Fatalf("missing search or list options: %v", err)
			}
			for _, name := range []string{"history", "recent", "favorites", "check-update", "update"} {
				option := strings.Replace(tt.list, "list", name, 1)
				if !strings.Contains(script, option) {
					t.Errorf("missing %s completion", option)
				}
			}
		})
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
