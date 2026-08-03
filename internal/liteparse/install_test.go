package liteparse

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseAssetName(t *testing.T) {
	cases := []struct {
		goos, goarch, want string
	}{
		{"linux", "amd64", "lit-linux-x64"},
		{"linux", "arm64", "lit-linux-arm64"},
		{"darwin", "amd64", "lit-darwin-x64"},
		{"darwin", "arm64", "lit-darwin-arm64"},
		{"windows", "amd64", "lit-windows-x64"},
	}
	for _, c := range cases {
		got, err := releaseAssetName(c.goos, c.goarch)
		if err != nil {
			t.Errorf("releaseAssetName(%s, %s): %v", c.goos, c.goarch, err)
			continue
		}
		if got != c.want {
			t.Errorf("releaseAssetName(%s, %s) = %s, want %s", c.goos, c.goarch, got, c.want)
		}
	}

	if _, err := releaseAssetName("plan9", "amd64"); err == nil {
		t.Error("releaseAssetName(plan9, amd64): expected error, got nil")
	}
}

func makeFixtureTarGz(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	files := map[string]string{
		"lit-linux-x64/lit":          "fake lit binary",
		"lit-linux-x64/libpdfium.so": "fake pdfium lib",
		"lit-linux-x64/README.md":    "should be skipped",
	}
	for name, content := range files {
		hdr := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write header: %v", err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("write content: %v", err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return buf.Bytes()
}

func TestDownloadAndExtract(t *testing.T) {
	fixture := makeFixtureTarGz(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(fixture)
	}))
	defer srv.Close()

	dest := t.TempDir()
	if err := downloadAndExtract(srv.URL, dest); err != nil {
		t.Fatalf("downloadAndExtract: %v", err)
	}

	lit, err := os.ReadFile(filepath.Join(dest, "lit"))
	if err != nil {
		t.Fatalf("read lit: %v", err)
	}
	if string(lit) != "fake lit binary" {
		t.Errorf("lit content = %q", lit)
	}

	pdfium, err := os.ReadFile(filepath.Join(dest, "libpdfium.so"))
	if err != nil {
		t.Fatalf("read libpdfium.so: %v", err)
	}
	if string(pdfium) != "fake pdfium lib" {
		t.Errorf("libpdfium.so content = %q", pdfium)
	}

	if _, err := os.Stat(filepath.Join(dest, "README.md")); !os.IsNotExist(err) {
		t.Errorf("README.md should have been skipped, stat err = %v", err)
	}
}

func TestDownloadAndExtractBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	if err := downloadAndExtract(srv.URL, t.TempDir()); err == nil {
		t.Error("expected error for 404 response, got nil")
	}
}
