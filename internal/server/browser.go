package server

import (
	"fmt"
	"os/exec"
	"runtime"
)

// OpenBrowser launches the OS-default browser at url. It returns
// immediately (the browser process is not waited on); callers should log a
// failure rather than treat it as fatal — the server is usable either way.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return fmt.Errorf("unsupported OS for browser auto-open: %s", runtime.GOOS)
	}
	return cmd.Start()
}
