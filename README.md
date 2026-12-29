# just

`just` is a lightweight TUI-based command container and runner written in Go. It allows you to organize, store, and execute your daily command-line snippets and scripts from anywhere with clean aliases, without cluttering your system or configuration files.

Built on top of Charm's **Bubble Tea** and **Lipgloss**, `just` offers a modern, visual CLI interface that adapts dynamically to your terminal size.

![Screenshot 1](assets/screenshot1.png)

![Screenshot 2](assets/screenshot2.png)

## Features

- 🖥️ **Alternate Screen Buffer Mode**: Full-screen interactive CLI dashboard that launches and exits cleanly without polluting your terminal scrollback history.
- 📐 **Viewport-Aware Scrollable TUI**: Compact header, virtualized scrollable commands table, dynamic layout wrapping, and an on-demand scrollable help viewer (`?`) so every screen fits any terminal size.
- 🔍 **Fuzzy Command Palette (`just -s`)**: Fast fuzzy search across aliases, descriptions, and commands with live preview, clipboard copy (`Ctrl+Y`, supporting Wayland `wl-copy`, X11 `xclip`/`xsel`, and native macOS/Windows APIs), quick edit (`Ctrl+E`), and favorites (`Ctrl+F`).
- 📊 **Local History & Smart Ranking**: Tracks executions locally (`--history`, `--favorites`, `--recent`) with cross-platform file locking and automatic gzip compaction (`history.json.gz`), ranking search ties by favorites, frequency, and recency.
- 🔄 **Verified Self-Update**: Check and install official GitHub releases with SHA-256 verification via `--check-update`, `--update`, or **Check for Updates** in the TUI across macOS, Linux, and Windows.
- 🛡️ **Safe Execution & Atomic Persistence**: Passes extra arguments literally (isolating trailing `#` comments) in direct and `JUST_RUN_FILE` modes, saves `~/.config/just/just.json` atomically (`0600`) with automatic `just.json.bak` backups, and provides TUI delete confirmation and `u` undo.
- 📂 **Directory Context Aware**: Run commands directly in the directories where they belong (e.g. current directory at time of creation, or a manually specified path with tilde `~` expansion).
- ⚡ **Adaptive Commands Table & Multi-Shell Support**: Dynamic column sizing for terminal width, native Windows/PowerShell execution (`pwsh`/`powershell`), and tab completion for PowerShell, Zsh, Bash, and Fish.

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

Run `just --check-update` to check the latest stable [SavNico/just release](https://github.com/SavNico/just/releases/latest) without downloading a binary or modifying any files. Run **`just --update`** (or select **Check for Updates** in the TUI) to replace the executable with the latest verified official release. Use `just --version` to confirm. No update checks run in the background.

Both commands work over HTTPS on macOS, Linux, and Windows (AMD64/ARM64), require a stable `major.minor.patch` version, and verify GitHub's SHA-256 asset digest before extraction.

- On **macOS / Linux**, the verified binary is staged next to the executable and swapped atomically. If the install directory requires root permissions (e.g., `/usr/local/bin`), `just` reports a clear error suggesting `sudo just --update` or manual installation.
- On **Windows**, the running `just.exe` is moved aside to `just.exe.old`, the verified binary is moved into place (rolling back if the swap fails), and `just.exe.old` is cleaned up automatically on the next startup.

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

Run **`just -s`** (`just --search`) or select **Search Commands** in the menu to open the fuzzy command palette. Type letters in order ignoring case (e.g., `dpl` matches `deploy`). Alias matches rank first, followed by description/command matches. Use **↑/↓** to preview the command and working directory, **Enter** to run, **Ctrl+E** to edit, **Ctrl+Y** to copy to the clipboard (uses `wl-copy` on Wayland, `xclip`/`xsel` on X11, and native APIs on macOS/Windows), **Ctrl+F** to toggle favorite (`★`), or **Esc** to cancel.

For equal text matches, favorites rank first, then higher run count, then most recent run, then alphabetical order. Execution history and favorites are stored locally under `~/.config/just/usage/` with cross-platform file locking and automatic gzip compaction into `history.json.gz`.

In the list, edit, and delete menus, press `d` or `x` to request deletion (`Enter` also works in **Delete Command**). Confirm with `y` or cancel with `n`/`Esc`. Press `u` to undo the most recent deletion once during the current TUI session (even if the list is empty). `just -d <alias>` deletes immediately without prompting.

In the TUI, press `?` from the menu or command list to open the scrollable help screen, `/` from the main menu to jump straight into Search, `PgUp`/`PgDn`/`g`/`G` to navigate long lists, and `Ctrl+C` to exit cleanly from any screen.

Extra arguments passed to `just <alias> [extra args...]` are preserved as literal values and inserted before any trailing `#` comment, both when running directly and when delegating via `JUST_RUN_FILE`.

---

## CLI Usage

```text
USAGE
  just <alias> [args...]    Run a registered command by its alias
  just [options]            Open the interactive TUI management panel
  just -l                   List all registered commands in a table
  just -s                   Search saved commands interactively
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
  --history                 Show command execution history
  --favorites               List favorite commands
  --recent                  List recently executed commands
  -e, --edit                Edit a command by alias
  -d, --delete              Delete a command by alias
  --completion <shell>      Generate shell completion script (powershell, zsh, bash, fish)
```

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

Your commands are saved atomically (with `0600` permissions and an automatic `just.json.bak` backup of the previous valid config) in:
`~/.config/just/just.json`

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
