// Alternative on-ramp into the `stories` table: instead of running the full
// ingest pipeline, ScanVault reads HU notes that are already sitting inside
// a vault's "Plataforma-<name>/" folders (from a prior run, or hand
// maintained) straight into the DB. Parsing is ported from the retired
// internal/storyboard package's frontmatter/heading scanner, trimmed to the
// fields the stories table actually needs.
//
// Phase E (story structure v2): the frontmatter is now the machine-readable
// carrier for persona/goal/value plus priority/estimate/dependencies —
// parsed by a hand-rolled `key: value` / `key: [a, b]` scanner good enough
// for the exact fields historia_usuario.tmpl writes (hand-edited exotic
// YAML — multiline strings, anchors, nested maps — is not supported). Legacy
// v1 notes without those keys fall back to the original "# HU-XXX — Como X
// quiero Y para Z" H1 regex, forever.
package review

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"telar/internal/schema"
)

type manifestEntry struct {
	ID   string `json:"id"`
	Tipo string `json:"tipo"`
	Ruta string `json:"ruta"`
}

var (
	huHeading = regexp.MustCompile(`(?m)^#\s+\S+\s+—\s+Como\s+(.+?)\s+quiero\s+(.+?)\s+para\s+(.+?)\s*$`)
	// gherkinBullet matches the v2 template's criteria rendering (after the
	// leading "- " is cut): **Dado** X **Cuando** Y **Entonces** Z.
	gherkinBullet = regexp.MustCompile(`^\*\*Dado\*\*\s*(.*?)\s*\*\*Cuando\*\*\s*(.*?)\s*\*\*Entonces\*\*\s*(.*)$`)
)

type parsedNote struct {
	Persona, Goal, Value string
	Criteria             []string
	Priority             string
	Estimate             string
	Dependencies         []string
	Technical            schema.AspectosTecnicos
}

// parseFrontmatter reads the `--- ... ---` block at the top of content, if
// any, into scalar and list values. Only the shapes historia_usuario.tmpl
// writes are recognized: `key: value`, `key: "quoted value"` (yamlEscape's
// \\ and \" undone), and `key: [a, b]`.
func parseFrontmatter(text string) (scalars map[string]string, lists map[string][]string) {
	scalars, lists = map[string]string{}, map[string][]string{}

	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r") != "---" {
		return scalars, lists
	}
	for _, line := range lines[1:] {
		line = strings.TrimRight(line, "\r")
		if line == "---" {
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch {
		case strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]"):
			var items []string
			for _, item := range strings.Split(value[1:len(value)-1], ",") {
				if item = strings.TrimSpace(item); item != "" {
					items = append(items, item)
				}
			}
			lists[key] = items
		case strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) && len(value) >= 2:
			inner := value[1 : len(value)-1]
			inner = strings.ReplaceAll(inner, `\"`, `"`)
			inner = strings.ReplaceAll(inner, `\\`, `\`)
			scalars[key] = inner
		default:
			scalars[key] = value
		}
	}
	return scalars, lists
}

// parseHUNote extracts a story's fields from its note. Frontmatter wins
// when it carries the v2 keys; the H1 heading regex remains as the fallback
// for legacy notes. Criteria parsing recognizes both the v2 Gherkin bullets
// and v1 plain bullets.
func parseHUNote(content []byte) parsedNote {
	var p parsedNote
	text := string(content)

	scalars, lists := parseFrontmatter(text)
	if scalars["rol"] != "" && scalars["necesidad"] != "" && scalars["beneficio"] != "" {
		p.Persona, p.Goal, p.Value = scalars["rol"], scalars["necesidad"], scalars["beneficio"]
	} else if m := huHeading.FindStringSubmatch(text); m != nil {
		p.Persona, p.Goal, p.Value = m[1], m[2], m[3]
	}
	p.Priority = scalars["prioridad"]
	p.Estimate = scalars["estimacion"]
	p.Dependencies = lists["dependencias"]

	if idx := strings.Index(text, "Criterios de aceptación"); idx >= 0 {
		for _, line := range strings.Split(text[idx:], "\n")[1:] {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "##") {
				break
			}
			after, ok := strings.CutPrefix(line, "- ")
			if !ok || after == "(sin criterios definidos)" {
				continue
			}
			if m := gherkinBullet.FindStringSubmatch(after); m != nil {
				c := schema.CriterioAceptacion{Dado: m[1], Cuando: m[2], Entonces: m[3]}
				p.Criteria = append(p.Criteria, c.Line())
			} else {
				p.Criteria = append(p.Criteria, after)
			}
		}
	}

	p.Technical = parseTechnicalSection(text)
	return p
}

// technicalFieldPrefixes maps the v2 template's "## Aspectos técnicos"
// bold labels to AspectosTecnicos fields; the bool marks list-valued
// (comma-joined) fields.
var technicalFieldPrefixes = []struct {
	prefix string
	list   bool
	assign func(*schema.AspectosTecnicos, string, []string)
}{
	{"**Notas:**", false, func(a *schema.AspectosTecnicos, s string, _ []string) { a.NotasTecnicas = s }},
	{"**Componentes afectados:**", true, func(a *schema.AspectosTecnicos, _ string, l []string) { a.ComponentesAfectados = l }},
	{"**Entidades de datos:**", true, func(a *schema.AspectosTecnicos, _ string, l []string) { a.EntidadesDatos = l }},
	{"**Dependencias técnicas:**", true, func(a *schema.AspectosTecnicos, _ string, l []string) { a.DependenciasTecnicas = l }},
}

// parseTechnicalSection reads the "## Aspectos técnicos" section the v2
// template renders back into its structured form. Absent section (v1 notes,
// or stories with no technical info) yields the zero value.
func parseTechnicalSection(text string) schema.AspectosTecnicos {
	var tec schema.AspectosTecnicos
	idx := strings.Index(text, "## Aspectos técnicos")
	if idx < 0 {
		return tec
	}
	for _, line := range strings.Split(text[idx:], "\n")[1:] {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "##") {
			break
		}
		for _, f := range technicalFieldPrefixes {
			value, ok := strings.CutPrefix(line, f.prefix)
			if !ok {
				continue
			}
			value = strings.TrimSpace(value)
			if !f.list {
				f.assign(&tec, value, nil)
				break
			}
			var items []string
			for _, item := range strings.Split(value, ",") {
				if item = strings.TrimSpace(item); item != "" {
					items = append(items, item)
				}
			}
			f.assign(&tec, "", items)
			break
		}
	}
	return tec
}

// ScanVault walks every "Plataforma-*" folder directly inside vaultDir and
// upserts one `stories` row per HU note listed in that platform's
// manifest.json. Re-scanning refreshes persona/goal/value/criteria (plus the
// v2 priority/estimate/dependencies/technical fields) from the note text but
// never touches status/completeness/story_outputs, so a story that already
// has review progress keeps it.
func ScanVault(conn *sql.DB, vaultDir string) (created, updated int, err error) {
	platformDirs, err := filepath.Glob(filepath.Join(vaultDir, "Plataforma-*"))
	if err != nil {
		return 0, 0, fmt.Errorf("glob platform folders: %w", err)
	}

	for _, platformDir := range platformDirs {
		info, statErr := os.Stat(platformDir)
		if statErr != nil || !info.IsDir() {
			continue
		}

		manifestPath := filepath.Join(platformDir, "manifest.json")
		data, readErr := os.ReadFile(manifestPath)
		if readErr != nil {
			continue // not a telar-generated platform folder
		}
		var entries []manifestEntry
		if err := json.Unmarshal(data, &entries); err != nil {
			return created, updated, fmt.Errorf("parsing %s: %w", manifestPath, err)
		}

		platform := filepath.Base(platformDir)
		for _, e := range entries {
			if e.Tipo != "historia-usuario" {
				continue
			}
			c, added, err := upsertScannedStory(conn, platform, platformDir, e)
			if err != nil {
				return created, updated, err
			}
			if added {
				created += c
			} else {
				updated += c
			}
		}
	}

	return created, updated, nil
}

// upsertScannedStory inserts or refreshes one HU note as a `stories` row.
// It always returns count=1 on success; added reports which counter to
// attribute it to.
func upsertScannedStory(conn *sql.DB, platform, platformDir string, e manifestEntry) (count int, added bool, err error) {
	content, err := os.ReadFile(filepath.Join(platformDir, e.Ruta))
	if err != nil {
		return 0, false, fmt.Errorf("reading %s: %w", e.Ruta, err)
	}
	parsed := parseHUNote(content)
	criteria := strings.Join(parsed.Criteria, "\n")
	sourceNotePath := filepath.ToSlash(e.Ruta)
	id := platform + "_" + e.ID

	dependencies, err := json.Marshal(orEmpty(parsed.Dependencies))
	if err != nil {
		return 0, false, err
	}
	technical := []byte("{}")
	if !parsed.Technical.Empty() {
		if technical, err = json.Marshal(parsed.Technical); err != nil {
			return 0, false, err
		}
	}

	var exists bool
	switch err := conn.QueryRow(`SELECT 1 FROM stories WHERE id = ?`, id).Scan(new(int)); err {
	case nil:
		exists = true
	case sql.ErrNoRows:
		exists = false
	default:
		return 0, false, err
	}

	if exists {
		_, err = conn.Exec(`
			UPDATE stories SET persona = ?, goal = ?, value = ?, criteria = ?,
				priority = ?, estimate = ?, dependencies = ?, technical = ?,
				source_note_path = ?, updated_at = datetime('now')
			WHERE id = ?`,
			parsed.Persona, parsed.Goal, parsed.Value, criteria,
			parsed.Priority, parsed.Estimate, string(dependencies), string(technical),
			sourceNotePath, id)
		if err != nil {
			return 0, false, fmt.Errorf("update story %s: %w", id, err)
		}
		return 1, false, nil
	}

	_, err = conn.Exec(`
		INSERT INTO stories (id, platform, hu_id, vault_dir, persona, goal, value, criteria,
			priority, estimate, dependencies, technical, source_note_path)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, platform, e.ID, platformDir, parsed.Persona, parsed.Goal, parsed.Value, criteria,
		parsed.Priority, parsed.Estimate, string(dependencies), string(technical), sourceNotePath)
	if err != nil {
		return 0, false, fmt.Errorf("insert story %s: %w", id, err)
	}
	if err := InsertAudit(conn, id, "", "scanned"); err != nil {
		return 0, false, err
	}
	return 1, true, nil
}

// orEmpty keeps JSON columns as "[]" rather than "null" for nil slices.
func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
