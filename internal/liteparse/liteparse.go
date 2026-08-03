// Package liteparse wraps the standalone `lit` binary
// (github.com/run-llama/liteparse) via os/exec for local PDF/DOCX text
// extraction.
//
// The binary must be the real standalone release artifact. The Python
// package of the same name is not an equivalent: liteparse 2.1.1 exports
// only `LiteParse`/`search_items`, so a thin wrapper around it can't stand
// in for the CLI used here.
//
// Deliberately does NOT fall back to exec.LookPath("lit") on PATH: on a
// typical dev machine /usr/bin/lit is LLVM's unrelated integrated tester, not
// this liteparse binary, and silently shelling out to it would be a confusing
// way to fail. The binary path must be explicit or found at the documented
// default cache location — see install.go for the auto-download that
// populates that location when an explicit path isn't given.
package liteparse

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// DefaultBinaryPath returns "<UserCacheDir>/telar/bin/lit" (".exe" on
// Windows, matching the "lit"/"lit.exe" names install.go's wantedAsset
// extracts from the release archive) — the per-OS cache location for the
// sidecar binary, overridable with --lit-bin.
func DefaultBinaryPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	name := "lit"
	if runtime.GOOS == "windows" {
		name = "lit.exe"
	}
	return filepath.Join(dir, "telar", "bin", name), nil
}

type Client struct {
	binaryPath string
}

// NewClient resolves and validates the `lit` binary path. An empty
// binaryPath auto-installs to DefaultBinaryPath() via EnsureInstalled if
// not already present there; an explicit binaryPath is taken as-is and
// must already exist — auto-install never overrides a caller-chosen path.
func NewClient(binaryPath string) (*Client, error) {
	if binaryPath == "" {
		path, err := EnsureInstalled()
		if err != nil {
			return nil, err
		}
		return &Client{binaryPath: path}, nil
	}
	if _, err := os.Stat(binaryPath); err != nil {
		return nil, fmt.Errorf(
			"liteparse binary not found at %s — download the standalone lit-<os>-<arch> "+
				"release from github.com/run-llama/liteparse (the \"Crates & CLI\" release "+
				"line) and place it there, or pass an explicit path: %w",
			binaryPath, err,
		)
	}
	return &Client{binaryPath: binaryPath}, nil
}

// ParseText runs `lit parse <path> --format text` and returns the full
// extracted text.
func (c *Client) ParseText(path string) (string, error) {
	cmd := exec.Command(c.binaryPath, "parse", path, "--format", "text", "-q")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("lit parse %s: %w (stderr: %s)", path, err, stderr.String())
	}
	return stdout.String(), nil
}
