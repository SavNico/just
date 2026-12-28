package completion

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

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

func Install() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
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
	return nil
}
