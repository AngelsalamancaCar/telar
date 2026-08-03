package review

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"telar/internal/schema"
	"telar/internal/vault"
)

// SeedStories inserts one `stories` row per HistoriaUsuario in extraction,
// called right after vault.Run writes vaultDir (the platform's vault
// subfolder). Idempotent: INSERT OR IGNORE keyed on the
// primary key, safe to call every time pipeline.Run reaches a completed
// generate_vault stage, including resumed/no-op calls.
func SeedStories(conn *sql.DB, extraction *schema.ExtraccionDiseno, vaultDir, language string) error {
	platform := platformID(extraction, vaultDir)

	for _, hu := range extraction.HistoriasUsuario {
		id := platform + "_" + hu.ID
		sourceNotePath := filepath.ToSlash(filepath.Join(
			"21 - Historias de usuario", hu.ID+" - "+vault.Slug(hu.Rol)+".md",
		))
		lines := make([]string, len(hu.CriteriosAceptacion))
		for i, c := range hu.CriteriosAceptacion {
			lines[i] = c.Line()
		}
		criteria := strings.Join(lines, "\n")
		templateData, err := json.Marshal(map[string]string{
			"persona": hu.Rol, "goal": hu.Necesidad, "value": hu.Beneficio, "criteria": criteria,
		})
		if err != nil {
			return err
		}
		dependencies, err := json.Marshal(orEmpty(hu.Dependencias))
		if err != nil {
			return err
		}
		technical := []byte("{}")
		if !hu.Tecnica.Empty() {
			if technical, err = json.Marshal(hu.Tecnica); err != nil {
				return err
			}
		}

		res, err := conn.Exec(`
			INSERT OR IGNORE INTO stories
				(id, platform, hu_id, vault_dir, language, persona, goal, value, criteria,
				 priority, estimate, dependencies, technical, template_data, source_note_path)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, platform, hu.ID, vaultDir, language,
			hu.Rol, hu.Necesidad, hu.Beneficio, criteria,
			hu.Prioridad, hu.Estimacion, string(dependencies), string(technical),
			string(templateData), sourceNotePath,
		)
		if err != nil {
			return fmt.Errorf("seed story %s: %w", id, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			if err := InsertAudit(conn, id, "", "seeded"); err != nil {
				return err
			}
		}
	}
	return nil
}

// platformID is collision-safe across multiple ingestion runs: HU IDs
// (HU-001, HU-002...) repeat per platform, and even vault.PlatformName's
// prose-derived name could collide across unrelated runs — hashing the
// actual resolved vault subfolder path (unique, since vault.Run reuses the
// same folder on reruns of the same platform) disambiguates both.
func platformID(extraction *schema.ExtraccionDiseno, vaultDir string) string {
	hash := sha256.Sum256([]byte(vaultDir))
	return vault.PlatformName(extraction) + "-" + hex.EncodeToString(hash[:])[:8]
}
