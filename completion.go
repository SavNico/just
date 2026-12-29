package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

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
        '-s:Search saved commands interactively'
        '--search:Search saved commands interactively'
        '--history:Show command execution history'
        '--favorites:List favorite commands'
        '--recent:List recently executed commands'
        '--check-update:Check for a newer official release'
        '--update:Replace this binary with a newer official release'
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

    local options="-h --help -v --version -l --list -s --search --history --favorites --recent --check-update --update -e --edit -d --delete --completion"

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
complete -c just -s s -l search -d 'Search saved commands interactively'
complete -c just -l history -d 'Show command execution history'
complete -c just -l favorites -d 'List favorite commands'
complete -c just -l recent -d 'List recently executed commands'
complete -c just -l check-update -d 'Check for a newer official release'
complete -c just -l update -d 'Replace this binary with a newer official release'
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
        @{ Text = '-s'; Desc = 'Search saved commands interactively' }
        @{ Text = '--search'; Desc = 'Search saved commands interactively' }
        @{ Text = '--history'; Desc = 'Show command execution history' }
        @{ Text = '--favorites'; Desc = 'List favorite commands' }
        @{ Text = '--recent'; Desc = 'List recently executed commands' }
        @{ Text = '--check-update'; Desc = 'Check for a newer official release' }
        @{ Text = '--update'; Desc = 'Replace this binary with a newer official release' }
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
