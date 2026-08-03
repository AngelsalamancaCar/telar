package liteparse

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

// releaseTag pins the github.com/run-llama/liteparse "Crates & CLI" release
// that DefaultBinaryPath's auto-install downloads from. Bump deliberately —
// this package assumes liteparse 2.1.x CLI behavior (`lit parse <path>
// --format text`, and the pdfium sidecar layout EnsureInstalled expects).
const releaseTag = "crates-v2.1.1"

// EnsureInstalled mkdir -p's the directory holding DefaultBinaryPath() and,
// if the `lit` binary isn't there yet, downloads and extracts it (along
// with its libpdfium.so/.dylib/.dll sidecar — lit loads pdfium relative to
// its own directory, so the two files must stay together) from the
// project's GitHub releases. Safe to call repeatedly: a no-op once the
// binary exists.
func EnsureInstalled() (string, error) {
	path, err := DefaultBinaryPath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	asset, err := releaseAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	url := fmt.Sprintf(
		"https://github.com/run-llama/liteparse/releases/download/%s/%s.tar.gz",
		releaseTag, asset,
	)
	if err := downloadAndExtract(url, dir); err != nil {
		return "", fmt.Errorf("auto-install lit binary from %s: %w", url, err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		return "", fmt.Errorf("chmod %s: %w", path, err)
	}
	return path, nil
}

// releaseAssetName maps a Go OS/arch pair to the liteparse release asset
// name, e.g. "lit-linux-x64" for (linux, amd64).
func releaseAssetName(goos, goarch string) (string, error) {
	var osName string
	switch goos {
	case "linux":
		osName = "linux"
	case "darwin":
		osName = "darwin"
	case "windows":
		osName = "windows"
	default:
		return "", fmt.Errorf("lit auto-install: unsupported OS %q", goos)
	}
	var archName string
	switch goarch {
	case "amd64":
		archName = "x64"
	case "arm64":
		archName = "arm64"
	default:
		return "", fmt.Errorf("lit auto-install: unsupported architecture %q", goarch)
	}
	return fmt.Sprintf("lit-%s-%s", osName, archName), nil
}

// downloadAndExtract streams the tar.gz at url and writes every regular
// file in it (named "lit"/"lit.exe" or ending in .so/.dylib/.dll) into
// destDir, flattening any directory prefix in the archive.
func downloadAndExtract(url, destDir string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %s", resp.Status)
	}

	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name := filepath.Base(hdr.Name)
		if !wantedAsset(name) {
			continue
		}
		if err := writeExtractedFile(filepath.Join(destDir, name), tr); err != nil {
			return err
		}
	}
	return nil
}

func wantedAsset(name string) bool {
	switch name {
	case "lit", "lit.exe":
		return true
	}
	switch filepath.Ext(name) {
	case ".so", ".dylib", ".dll":
		return true
	}
	return false
}

func writeExtractedFile(path string, r io.Reader) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, r)
	return err
}
