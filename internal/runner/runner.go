package runner

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"

	"github.com/SavNico/just/internal/domain"
)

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

// Run returns the command's exit status. Only launch or delegation failures
// produce an error for the CLI to report.
func Run(targetCmd domain.CommandInfo, extraArgs []string) (int, error) {
	// Check if we should delegate execution to the parent shell via a temp file
	runFile := os.Getenv("JUST_RUN_FILE")
	if runFile != "" {
		exportCmd := buildRunFileContent(targetCmd.Directory, targetCmd.Command, runtime.GOOS, extraArgs...)
		err := os.WriteFile(runFile, []byte(exportCmd), 0600)
		if err != nil {
			return 1, fmt.Errorf("writing command to run file: %w", err)
		}
		return 0, nil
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

	if err := c.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), nil
		}
		return 1, fmt.Errorf("executing command: %w", err)
	}
	return 0, nil
}
