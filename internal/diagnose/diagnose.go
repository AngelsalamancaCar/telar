// Package diagnose does per-document routing between native (image/PDF sent
// as-is to the extraction package) and liteparse.
//
// Routing a PDF needs two signals: average chars/page and embedded image
// count. This package shells out to poppler-utils (pdfinfo/pdftotext/
// pdfimages) to compute them. Two alternatives were ruled out: there is no
// good pure-Go PDF-rendering library to measure them directly, and the
// liteparse `lit` binary's JSON output (checked empirically against sample
// PDFs) carries no embedded-image signal at all — only OCR-scored text
// spans. The thresholds below were calibrated on four sample PDFs (two
// text-only, two image-heavy) against a PyMuPDF implementation of the same
// two signals, agreeing on all four.
package diagnose

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"telar/internal/config"
	"telar/internal/state"
)

type Entry struct {
	File          string `json:"file"`
	Route         string `json:"route"`
	Justification string `json:"justification"`
}

// Preview routes every file directly in dir, exactly like Run's per-file
// routing, but read-only: no _preprocesamiento writes, no state.json, no
// error on an empty directory. It lets the Ingest UI show the user what a
// run would do (POST /api/diagnose) before InputDir has even been copied
// into a raw_inputs/ snapshot.
func Preview(dir string) ([]Entry, error) {
	files, err := sortedFiles(dir)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(files))
	for _, path := range files {
		entry, err := routeDocument(path)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Run routes every file in cfg.RawInputsDir, writing diagnostico.json.
func Run(cfg config.PipelineConfig, st *state.Manager) ([]Entry, error) {
	if st.IsDone("diagnose") {
		log.Println("[diagnose] already done, skipping.")
		return loadDiagnostico(cfg.DiagnosticoPath())
	}

	rawFiles, err := sortedFiles(cfg.RawInputsDir)
	if err != nil {
		return nil, err
	}
	if len(rawFiles) == 0 {
		return nil, fmt.Errorf("raw_inputs/ is empty — run ingest first")
	}

	diagnostico := make([]Entry, 0, len(rawFiles))
	for _, path := range rawFiles {
		entry, err := routeDocument(path)
		if err != nil {
			return nil, err
		}
		diagnostico = append(diagnostico, entry)
	}

	if err := state.AtomicWrite(cfg.DiagnosticoPath(), diagnostico); err != nil {
		return nil, err
	}

	for _, e := range diagnostico {
		log.Printf("[diagnose] %s → %s: %s", e.File, e.Route, e.Justification)
	}

	if err := st.MarkDone("diagnose"); err != nil {
		return nil, err
	}
	log.Printf("[diagnose] done — %d document(s) routed.", len(diagnostico))
	return diagnostico, nil
}

func routeDocument(path string) (Entry, error) {
	name := filepath.Base(path)
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	entry := Entry{File: name}

	switch {
	case config.ImageExtensions["."+ext]:
		entry.Route = "native_image"
		entry.Justification = "Standalone image; sent as image block to Claude."
	case ext == "pdf":
		sendNative, justification, err := hasImagesOrNoText(path)
		if err != nil {
			return Entry{}, err
		}
		if sendNative {
			entry.Route = "native_pdf"
		} else {
			entry.Route = "liteparse"
		}
		entry.Justification = justification
	case ext == "docx":
		entry.Route = "liteparse"
		entry.Justification = "DOCX cannot be sent natively; using LiteParse."
	default:
		entry.Route = "unsupported"
		entry.Justification = fmt.Sprintf("Extension .%s not handled.", ext)
	}
	return entry, nil
}

// hasImagesOrNoText decides whether a PDF must go to Claude natively: true
// if it embeds any image, or if its text-per-page average is low enough to
// suggest a scan. See the package comment for how the thresholds were set.
func hasImagesOrNoText(pdfPath string) (sendNative bool, justification string, err error) {
	pages, err := pdfPageCount(pdfPath)
	if err != nil {
		return false, "", err
	}
	textChars, err := pdfTextChars(pdfPath, pages)
	if err != nil {
		return false, "", err
	}
	imageCount, err := pdfImageCount(pdfPath)
	if err != nil {
		return false, "", err
	}

	if imageCount > 0 {
		return true, fmt.Sprintf("PDF contains %d embedded image(s); sending native to Claude.", imageCount), nil
	}
	if pages > 0 && textChars < 50*pages {
		return true, "PDF has <50 chars/page on average — likely scanned; sending native to Claude.", nil
	}
	return false, fmt.Sprintf("PDF is text-only (%d chars, %d images); using LiteParse.", textChars, imageCount), nil
}

var pagesLineRe = regexp.MustCompile(`^Pages:\s+(\d+)`)

func pdfPageCount(path string) (int, error) {
	out, err := exec.Command("pdfinfo", path).Output()
	if err != nil {
		return 0, fmt.Errorf("pdfinfo %s: %w", path, err)
	}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		if m := pagesLineRe.FindStringSubmatch(scanner.Text()); m != nil {
			return strconv.Atoi(m[1])
		}
	}
	return 0, fmt.Errorf("pdfinfo %s: no Pages: line found", path)
}

// pdfTextChars sums len(strings.TrimSpace(pageText)) across pages. Trimming
// per page (rather than counting the whole output) is what makes a page of
// pure whitespace count as zero, which is how a scan gets detected.
// pdftotext separates pages with a form-feed (\f) character.
func pdfTextChars(path string, pages int) (int, error) {
	out, err := exec.Command("pdftotext", path, "-").Output()
	if err != nil {
		return 0, fmt.Errorf("pdftotext %s: %w", path, err)
	}
	parts := strings.Split(string(out), "\f")
	total := 0
	for i, p := range parts {
		if i >= pages {
			break
		}
		total += len(strings.TrimSpace(p))
	}
	return total, nil
}

// pdfImageCount counts embedded image objects (pdfimages -list emits one row
// per image/soft-mask, after a fixed 2-line header).
func pdfImageCount(path string) (int, error) {
	out, err := exec.Command("pdfimages", "-list", path).Output()
	if err != nil {
		return 0, fmt.Errorf("pdfimages %s: %w", path, err)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) <= 2 {
		return 0, nil
	}
	return len(lines) - 2, nil
}

func sortedFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

func loadDiagnostico(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}
