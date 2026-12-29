# just

`just` is a lightweight TUI-based command container and runner written in Go. It allows you to organize, store, and execute your daily command-line snippets and scripts from anywhere with clean aliases, without cluttering your system or configuration files.

Built on top of Charm's **Bubble Tea** and **Lipgloss**, `just` offers a modern, visual CLI interface that adapts dynamically to your terminal size.

![Screenshot](assets/screenshot.png)

## Features

- 🖥️ **Alternate Screen Buffer Mode**: Full-screen interactive CLI dashboard that launches and exits cleanly without polluting your terminal scrollback history.
- 📐 **Dynamic Layout Wrapping**: Help banners, options, and boxes automatically wrap based on terminal viewport width.
- 📊 **Adaptive Commands Table**: Fully expands columns to terminal width. The `ALIAS` and `COMMAND` columns size dynamically to fit content (capped at 1/4 of the viewport size), allocating remaining space to the `DESCRIPTION` and `DIRECTORY` columns.
- 📂 **Directory Context Aware**: Run commands directly in the directories where they belong (e.g. current directory at time of creation, or a manually specified path with tilde `~` expansion).
- 💾 **Global Persistence**: Saves all configurations in a single global JSON file at `~/.config/just/just.json`.

---

## Installation

### macOS / Linux (via curl)

You can download and install the latest compiled binary automatically using:

```bash
curl -sSL https://raw.githubusercontent.com/SavNico/just/main/install.sh | sh
```

*Note: The script detects your OS (macOS/Linux) and CPU architecture, downloads the tarball, extracts it, and installs it to `/usr/local/bin/just`.*

### Windows (PowerShell)

You can install the latest release automatically on Windows using PowerShell:

```powershell
irm https://raw.githubusercontent.com/SavNico/just/main/install.ps1 | iex
```

*Note: The script detects your architecture (Amd64/Arm64), downloads the zip archive, extracts `just.exe`, places it in `%LOCALAPPDATA%\Programs\just`, adds it to your user `PATH`, and sets up PowerShell tab completion.*

### Updating just

Run `just --check-update` to check the latest stable [SavNico/just release](https://github.com/SavNico/just/releases/latest) without downloading a binary or changing any files. Run **`just --update`** to replace the executable you invoked (the target of a symlink) if the release is newer. Use `just --version` to confirm. No update checks run in the background.

Both commands use GitHub over HTTPS and support macOS, Linux and Windows on AMD64 and ARM64. Updates require a stable `major.minor.patch` version, a matching archive and GitHub's SHA-256 digest. The digest verifies the download, not an independent publisher signature. **Updating a custom build replaces it with the official binary**, including any local changes. For package-managed installations, use your package manager instead.

The updater stages the verified binary beside the original and replaces it in one rename. It needs a writable installation directory, never requests elevated privileges and leaves commands and history alone. If replacement fails (for example, Windows locks a running `just.exe`), the original stays in place. Close `just` and install manually from the release page. Network errors, GitHub rate limits and failed verification also stop the update.

### Building from Source

To compile and install manually from source, ensure you have **Go** installed:

```bash
# Clone the repository
git clone https://github.com/SavNico/just.git
cd just

# Compile the binary
go build -o just
# (On Windows: go build -o just.exe)

# Move to your path (Linux/macOS)
sudo mv just /usr/local/bin/
```

---

## How It Works

1. Run **`just`** from your shell to open the interactive panel.
2. Select **Add Command** to name your command, set its execution directory, enter the shell command itself, add a description, and assign an **Alias**.
3. View, edit, or delete registered commands via the **List Commands**, **Edit Command**, or **Delete Command** menus in the TUI (or press `e` to edit directly from the list view).
4. Execute any command from anywhere using its alias:
   ```bash
   just <alias> [extra args...]
   ```

Run **`just -s`** (`just --search`) or select **Search Commands** in the menu. Type letters in order, ignoring case: `dpl` matches `deploy`. Search ranks alias matches first, then matches in the description or command. Use **↑/↓** to preview the command and working directory, **Enter** to run it, or **Esc** to cancel. **Ctrl+E** opens the editor and **Ctrl+Y** copies the saved command to the system clipboard without running it.

Press **Ctrl+F** in search to toggle a favorite (★). Each row shows its run count. For equally good text matches, favorites come first, then more frequent runs, then more recent runs, then alphabetical order. Leave the search empty to rank all commands this way.

In the list, edit, and delete menus, press `d` or `x` to request deletion (`Enter` also works in **Delete Command**). Check the alias, then press `y` to confirm or `n`/`Esc` to cancel. Press `u` in a list to undo the most recent deletion once during this TUI session, even if the list is empty. Undo keeps other edits and refuses to overwrite a reused alias. The CLI flags `-d` and `--delete` still delete immediately without prompting.

The saved command is a shell script, so pipes, redirects, and variable expansion still work. `just` passes extra arguments as literal values to the final command, before any trailing `#` comment. This applies both when running directly and when delegating to a parent shell through `JUST_RUN_FILE`.

Quote arguments in your own shell to prevent expansion before `just` receives them. For example, if `show` is saved as `printf '<%s>\n'` on macOS or Linux:

```bash
just show 'two words' "O'Brien" '' '$HOME; echo hello'
# <two words>
# <O'Brien>
# <>
# <$HOME; echo hello>
```

---

## CLI Usage

```text
USAGE
  just <alias> [args...]    Run a registered command by its alias
  just [options]            Open the interactive TUI management panel
  just -l                   List all registered commands in a table
  just -s                   Open interactive command search
  just -e <alias>           Edit a registered command by its alias
  just -d <alias>           Delete a registered command by its alias
  just --completion <shell> Generate shell completion script

OPTIONS
  -h, --help                Show the CLI help menu
  -v, --version             Show version information
  --check-update            Check for a newer official release
  --update                  Replace this binary with a newer official release
  -l, --list                List all registered commands in a table
  -s, --search              Search saved commands interactively
  --history                 Show every run, newest first
  --recent                  Show each used alias once, most recent first
  --favorites               List favorite aliases alphabetically
  -e, --edit                Edit a command by alias
  -d, --delete              Delete by alias without prompting
  --completion <shell>      Generate shell completion script (powershell, zsh, bash, fish)
```

---

## History and favorites

`just --history` shows the alias, UTC start time, duration and exit code for each direct run, including nonzero exits. With `JUST_RUN_FILE`, a successful handoff counts as a run but shows `delegated` with no duration: only the parent shell knows the outcome. Missing aliases, failed launches and failed handoffs don't count.

`just --recent` and `just --favorites` show counts and the last run for currently registered aliases. Usage belongs to the **alias name**: editing the script keeps it, renaming doesn't transfer it, and deleting doesn't erase it from history. Restoring or reusing a name brings back its counts and favorite status.

Usage stays local in `~/.config/just/usage/`, separate from `just.json` (directory `0700`, files `0600` on Unix). These files never include scripts, arguments, working directories or output. Recording is best effort and never changes command output or exit status.

Each run or favorite toggle adds a private event file. When a write brings the total to 128 or more loose events, including events from older versions, `just` automatically combines them with `history.json.gz`. **All history and favorite changes are retained**; compaction reduces the file count, not the number of events. Older versions cannot read the archive, so downgrading will show incomplete history, counts and favorites. To clear all history and favorites, remove the usage directory while `just` is not running.

---

## Shell Autocompletion

`just` supports dynamic tab completion for registered command aliases, descriptions, and CLI flags.

You can configure autocompletion automatically by running:

```bash
just --install-completion
```

Or manually configure your favorite shell:

### PowerShell (Windows / macOS / Linux)

Add to your PowerShell profile (`$PROFILE`):

```powershell
if (Get-Command just -ErrorAction SilentlyContinue) {
    just --completion powershell | Out-String | Invoke-Expression
}
```

### Zsh (macOS / Linux)

Add to your `~/.zshrc`:

```zsh
eval "$(just --completion zsh)"
```

### Bash

Add to your `~/.bashrc`:

```bash
eval "$(just --completion bash)"
```

### Fish

Add to your `~/.config/fish/config.fish`:

```fish
just --completion fish | source
```

---

## Configuration File

Your commands are saved in:
`~/.config/just/just.json`

Each save replaces the file atomically and keeps the previous version in `just.json.bak` alongside it. Both are written with private permissions (`0600` on Unix). If the current file is invalid or the backup fails, `just` reports the error and leaves the original in place. Fix the JSON or restore a known-good backup before retrying.

Example file format:
```json
{
  "commands": [
    {
      "title": "deploy",
      "command": "docker-compose up -d --build",
      "description": "Starts local docker containers",
      "directory": "/Users/user/Projects/webapp"
    }
  ]
}
```

---

## Support / Sponsor

If you find `just` helpful and want to support its development, you can sponsor the project via:

- [Mercado Pago](https://link.mercadopago.com.ar/savnicogithub)

---

## License

This project is licensed under the **MIT License**. See the LICENSE file for details.
