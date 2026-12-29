package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildRunFileContent(t *testing.T) {
	// Unix delegation
	unixOut := buildRunFileContent("/var/log", "echo hi", "linux")
	expectedUnix := "(cd '/var/log' && echo hi)"
	if unixOut != expectedUnix {
		t.Errorf("expected %q, got %q", expectedUnix, unixOut)
	}

	// Windows delegation
	winOut := buildRunFileContent(`C:\Users\User\Projects`, "echo hi", "windows")
	expectedWin := `& { Set-Location 'C:\Users\User\Projects'; echo hi }`
	if winOut != expectedWin {
		t.Errorf("expected %q, got %q", expectedWin, winOut)
	}

	// Windows directory with quotes
	winOutQuotes := buildRunFileContent(`C:\User's\Projects`, "echo hi", "windows")
	expectedWinQuotes := `& { Set-Location 'C:\User''s\Projects'; echo hi }`
	if winOutQuotes != expectedWinQuotes {
		t.Errorf("expected %q, got %q", expectedWinQuotes, winOutQuotes)
	}

	// No directory and no args
	emptyDirOut := buildRunFileContent("", "echo hi", "windows")
	if emptyDirOut != "echo hi" {
		t.Errorf("expected %q, got %q", "echo hi", emptyDirOut)
	}

	// Windows typographic single quote escaping
	typo := quoteShellWord("it’s‘a‚b‛c", "windows")
	wantTypo := "'it’’s‘‘a‚‚b‛‛c'"
	if typo != wantTypo {
		t.Errorf("expected %q, got %q", wantTypo, typo)
	}
}

// Run the CLI in a subprocess to check the saved command's exit status and exact stdout.
func TestRunnerCLI(t *testing.T) {
	if os.Getenv("JUST_TEST_CLI") == "1" && len(os.Args) > 2 && os.Args[2] == "--" {
		os.Exit(runCLI(os.Args[3:]))
	}
	if testing.Short() {
		t.Skip("runs external commands")
	}

	script := `show() { printf '<%s>' "$@"; return 23; }; printf '%s:' "${PWD##*/}" && show saved`
	if runtime.GOOS == "windows" {
		script = `[Console]::OutputEncoding = [Text.Encoding]::UTF8; function show { foreach ($arg in $args) { [Console]::Write('<' + $arg + '>') }; exit 23 }; [Console]::Write($PWD.Path.Split('\')[-1] + ':'); show saved`
	}
	const work = "test's directory"
	const prefix = work + ":<saved>"
	type scenario struct {
		name   string
		dir    string
		script string
		args   []string
		want   string
		code   int
	}
	cases := []scenario{
		{"no extra arguments", work, script, nil, prefix, 23},
		{"literal words", work, script, []string{"two words", "", "O'Brien", "café 世界", "it’s"}, prefix, 23},
		{"shell syntax", work, script, []string{"*", "$HOME", "$(echo expanded)", "; echo injected > marker"}, prefix, 23},
		{"trailing comment", work, script + " # note", []string{"extra"}, prefix, 23},
		{"newline after comment", work, script + " # note", []string{"extra\nprintf injected # "}, prefix, 23},
		{"quoted hash", work, script + ` "word # one" 'word # two'`, []string{"extra"}, prefix + "<word # one><word # two>", 23},
	}
	if runtime.GOOS != "windows" {
		const commented = `printf "<%s>" saved # note`
		cases = append(cases,
			scenario{"commented printf", "", commented, []string{"extra"}, "<saved>", 0},
			scenario{"commented printf with newline", "", commented, []string{"extra\nprintf injected # "}, "<saved>", 0},
			scenario{"saved positional parameters", work, `printf '<%s>' "$1" "$#"`, []string{"extra"}, "<><0>", 0},
		)
	}
	for _, tt := range cases {
		for _, mode := range []string{"direct", "delegated"} {
			t.Run(mode+"/"+tt.name, func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				t.Setenv("USERPROFILE", home)
				dir := ""
				if tt.dir != "" {
					dir = filepath.Join(home, tt.dir)
					if err := os.Mkdir(dir, 0700); err != nil {
						t.Fatal(err)
					}
				}
				path, err := getGlobalConfigPath()
				if err != nil {
					t.Fatal(err)
				}
				cfg := Config{Commands: []CommandInfo{{Title: "probe", Command: tt.script, Directory: dir}}}
				if err := saveConfig(path, cfg); err != nil {
					t.Fatal(err)
				}

				runFile := ""
				if mode == "delegated" {
					runFile = filepath.Join(home, "run")
				}
				t.Setenv("JUST_RUN_FILE", runFile)
				args := append([]string{"-test.run=^TestRunnerCLI$", "--", "probe"}, tt.args...)
				cmd := exec.Command(os.Args[0], args...)
				cmd.Env = append(os.Environ(), "JUST_TEST_CLI=1")
				cmd.Dir = home
				if mode == "delegated" {
					checkRunnerOutput(t, cmd, 0, "")
					content, err := os.ReadFile(runFile)
					if err != nil {
						t.Fatal(err)
					}
					if !strings.Contains(string(content), strings.TrimSuffix(tt.script, " # note")) {
						t.Fatalf("delegation changed the stored script: %q", content)
					}
					cmd = exec.Command("sh", "-c", string(content))
					if runtime.GOOS == "windows" {
						cmd = exec.Command("powershell", "-NoProfile", "-Command", string(content))
					}
					cmd.Dir = home
				}

				want := tt.want
				for _, arg := range tt.args {
					want += "<" + arg + ">"
				}
				checkRunnerOutput(t, cmd, tt.code, want)
				if _, err := os.Stat(filepath.Join(home, tt.dir, "marker")); !os.IsNotExist(err) {
					t.Errorf("expected no marker file, stat returned %v", err)
				}
			})
		}
	}
}

func checkRunnerOutput(t *testing.T, cmd *exec.Cmd, code int, want string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatal(err)
	}
	if got := cmd.ProcessState.ExitCode(); got != code || stdout.String() != want || stderr.Len() != 0 {
		t.Errorf("got exit %d, stdout %q, stderr %q; want exit %d, stdout %q, empty stderr", got, stdout.String(), stderr.String(), code, want)
	}
}
