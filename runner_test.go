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

// Run the CLI in a subprocess so main can exit with the saved command's status.
func TestRunnerCLI(t *testing.T) {
	if os.Getenv("JUST_TEST_CLI") == "1" && len(os.Args) > 2 && os.Args[2] == "--" {
		os.Args = os.Args[2:]
		main()
		os.Exit(0)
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

// Exercise the Windows delegation syntax even on hosts without PowerShell.
func TestPowerShellRunFileArguments(t *testing.T) {
	args := []string{"two words", "", "O'Brien", "it’s", "$HOME; $(echo expanded)", "世界"}
	got := buildRunFileContent(`C:\test's directory`, `Get-Date | Write-Output 'a # b' # note`, "windows", args...)
	want := `& { Set-Location 'C:\test''s directory'; $__justArgs = @('two words', '', 'O''Brien', 'it’’s', '$HOME; $(echo expanded)', '世界'); Get-Date | Write-Output 'a # b' @__justArgs # note
 }`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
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
