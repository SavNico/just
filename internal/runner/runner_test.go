package runner

import "testing"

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

	// No directory
	emptyDirOut := buildRunFileContent("", "echo hi", "windows")
	if emptyDirOut != "echo hi" {
		t.Errorf("expected %q, got %q", "echo hi", emptyDirOut)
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
