// PipelineConfig centralises the ingestion pipeline's path layout. Every
// intermediate path is derived from InputDir so nothing else in the pipeline
// needs to hardcode paths.
package config

import (
	"os"
	"path/filepath"
)

const (
	Model         = "claude-opus-4-8"
	PrepDirName   = "_preprocesamiento"
	NativePDFMime = "application/pdf"
)

// SupportedExtensions are the input document extensions ingest.go will copy.
var SupportedExtensions = map[string]bool{
	".pdf": true, ".docx": true, ".png": true, ".jpg": true, ".jpeg": true,
}

// ImageExtensions are routed as native_image by diagnose.
var ImageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true,
}

// ImageMime maps a (dot-less, lowercase) image extension to its MIME type.
var ImageMime = map[string]string{
	"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg",
}

type PipelineConfig struct {
	InputDir string
	Language string

	PrepDir           string
	RawInputsDir      string
	ParsedDir         string
	PayloadDir        string
	ExtractPackageDir string
}

// NewPipelineConfig derives every intermediate path from inputDir. All of
// them live under inputDir/_preprocesamiento, so a run leaves the source
// documents untouched and everything it generates is discardable.
func NewPipelineConfig(inputDir, language string) PipelineConfig {
	prepDir := filepath.Join(inputDir, PrepDirName)
	return PipelineConfig{
		InputDir:          inputDir,
		Language:          language,
		PrepDir:           prepDir,
		RawInputsDir:      filepath.Join(prepDir, "raw_inputs"),
		ParsedDir:         filepath.Join(prepDir, "parsed"),
		PayloadDir:        filepath.Join(prepDir, "payload"),
		ExtractPackageDir: filepath.Join(prepDir, "extract_package"),
	}
}

func (c PipelineConfig) DiagnosticoPath() string {
	return filepath.Join(c.PrepDir, "diagnostico.json")
}

func (c PipelineConfig) ExtractionPath() string {
	return filepath.Join(c.PrepDir, "extraction.json")
}

func (c PipelineConfig) StatePath() string {
	return filepath.Join(c.PrepDir, "state.json")
}

// EnsureDirs creates the pipeline's working directories. ExtractPackageDir
// is absent on purpose: internal/extract creates it when it actually writes
// a hand-off package, so an empty one never suggests a pending extraction.
func (c PipelineConfig) EnsureDirs() error {
	for _, d := range []string{c.PrepDir, c.RawInputsDir, c.ParsedDir, c.PayloadDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}
