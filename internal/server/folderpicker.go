package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
)

// handlePickFolder shells out to the OS-native folder picker and returns the
// chosen absolute path (empty string if the user cancelled). This has to be
// server-side: a browser <input type=file webkitdirectory> never exposes an
// absolute filesystem path, by design, so the picker has to come from the OS
// rather than the DOM.
func handlePickFolder(w http.ResponseWriter, r *http.Request) {
	path, err := pickFolderNative()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"path": path})
}

func pickFolderNative() (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// -STA: FolderBrowserDialog needs a single-threaded apartment.
		script := `Add-Type -AssemblyName System.Windows.Forms
$f = New-Object System.Windows.Forms.FolderBrowserDialog
if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { Write-Output $f.SelectedPath }`
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	case "darwin":
		cmd = exec.Command("osascript", "-e", "POSIX path of (choose folder)")
	case "linux":
		cmd = exec.Command("zenity", "--file-selection", "--directory")
	default:
		return "", fmt.Errorf("folder picker not supported on %s", runtime.GOOS)
	}

	out, err := cmd.Output()
	if err != nil {
		// A missing picker binary (zenity not installed, etc.) is a real
		// error; a non-zero exit with no output is the user hitting Cancel.
		if _, ok := err.(*exec.Error); ok {
			return "", err
		}
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
}
