// Package vault renders the validated extraction into a new
// "Plataforma-<name>/" folder of interlinked Markdown notes inside an
// existing Obsidian vault, plus a manifest.json describing them.
package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"telar/internal/config"
	"telar/internal/schema"
	"telar/internal/state"
)

// slugDisallowed strips everything that isn't a letter, digit, underscore,
// whitespace, or hyphen. The classes are deliberately Unicode-aware rather
// than ASCII-only: note titles are Spanish, so accented characters must
// survive slugging instead of being dropped from the filename.
var slugDisallowed = regexp.MustCompile(`[^\p{L}\p{N}_\s-]`)

// Slug sanitizes text for use as a filename fragment.
func Slug(text string) string {
	cleaned := slugDisallowed.ReplaceAllString(text, "")
	cleaned = strings.TrimSpace(cleaned)
	cleaned = strings.ReplaceAll(cleaned, " ", "-")
	runes := []rune(cleaned)
	if len(runes) > 60 {
		runes = runes[:60]
	}
	return string(runes)
}

func isAlpha(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// capitalize upper-cases the first rune and lower-cases every other one.
// Note this is not Go's title-casing, which leaves the rest of the word
// untouched: "PLATAFORMA" must come out "Plataforma", not "PLATAFORMA".
func capitalize(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	first := strings.ToUpper(string(runes[0]))
	rest := strings.ToLower(string(runes[1:]))
	return first + rest
}

// PlatformName derives the platform folder's name: take the first 4 words
// of objetivo, keep only the alphabetic ones, capitalize each, join with
// "-". Note this is "first 4 words, then filter" — not "first 4 alphabetic
// words"; changing that would rename existing platform folders, so the
// order is load-bearing.
func PlatformName(extraction *schema.ExtraccionDiseno) string {
	words := strings.Fields(extraction.Objetivo)
	if len(words) > 4 {
		words = words[:4]
	}
	var parts []string
	for _, w := range words {
		if isAlpha(w) {
			parts = append(parts, capitalize(w))
		}
	}
	if len(parts) == 0 {
		return "Plataforma"
	}
	return strings.Join(parts, "-")
}

type manifestEntry struct {
	ID      string   `json:"id"`
	Tipo    string   `json:"tipo"`
	Ruta    string   `json:"ruta"`
	Titulo  string   `json:"titulo"`
	Enlaces []string `json:"enlaces"`
}

// Run renders extraction into outputBase (an existing Obsidian vault
// directory) as a new "Plataforma-<name>/" folder. It returns the vault
// subfolder's path.
func Run(cfg config.PipelineConfig, st *state.Manager, extraction *schema.ExtraccionDiseno, outputBase string) (string, error) {
	platform := PlatformName(extraction)
	vaultDir := filepath.Join(outputBase, "Plataforma-"+platform)

	if st.IsDone("generate_vault") {
		return vaultDir, nil
	}

	huDir := filepath.Join(vaultDir, "21 - Historias de usuario")
	if err := os.MkdirAll(huDir, 0o755); err != nil {
		return "", err
	}

	var manifest []manifestEntry

	writeNote := func(path, content, id, tipo, titulo string, enlaces []string) error {
		if err := state.AtomicWriteBytes(path, []byte(content)); err != nil {
			return err
		}
		rel, err := filepath.Rel(vaultDir, path)
		if err != nil {
			return err
		}
		manifest = append(manifest, manifestEntry{
			ID: id, Tipo: tipo, Ruta: filepath.ToSlash(rel), Titulo: titulo, Enlaces: enlaces,
		})
		return nil
	}

	// 00 - Índice (MOC)
	content, err := render("indice.tmpl", indiceContext{
		Titulo:           "Plataforma " + platform,
		HistoriasUsuario: extraction.HistoriasUsuario,
	})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "00 - Índice (MOC).md"), content, "MOC", "moc", "Plataforma "+platform, []string{
		"10 - Objetivo", "11 - Alcance", "12 - Límites y exclusiones",
		"20 - Actores y roles", "30 - Requisitos funcionales",
		"31 - Requisitos no funcionales", "40 - Restricciones técnicas",
		"50 - Glosario", "60 - Riesgos y supuestos",
	}); err != nil {
		return "", err
	}

	// 10 - Objetivo
	content, err = render("objetivo.tmpl", objetivoContext{Objetivo: extraction.Objetivo})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "10 - Objetivo.md"), content, "objetivo", "objetivo", "Objetivo",
		[]string{"11 - Alcance", "12 - Límites y exclusiones"}); err != nil {
		return "", err
	}

	// 11 - Alcance
	content, err = render("alcance.tmpl", alcanceContext{Alcance: extraction.Alcance})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "11 - Alcance.md"), content, "alcance", "alcance", "Alcance",
		[]string{"10 - Objetivo", "12 - Límites y exclusiones"}); err != nil {
		return "", err
	}

	// 12 - Límites y exclusiones
	content, err = render("limites.tmpl", limitesContext{LimitesExclusiones: extraction.LimitesExclusiones})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "12 - Límites y exclusiones.md"), content,
		"limites_exclusiones", "limites-exclusiones", "Límites y exclusiones",
		[]string{"10 - Objetivo", "11 - Alcance"}); err != nil {
		return "", err
	}

	// 20 - Actores y roles
	content, err = render("actores.tmpl", actoresContext{Actores: extraction.Actores})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "20 - Actores y roles.md"), content,
		"actores", "actores", "Actores y roles",
		[]string{"30 - Requisitos funcionales"}); err != nil {
		return "", err
	}

	// 21 - Historias de usuario (individual notes)
	huBasenames := make(map[string]string, len(extraction.HistoriasUsuario))
	for _, hu := range extraction.HistoriasUsuario {
		huBasenames[hu.ID] = hu.ID + " - " + Slug(hu.Rol)
	}
	for _, hu := range extraction.HistoriasUsuario {
		fname := huBasenames[hu.ID] + ".md"
		var depLinks []string
		for _, dep := range hu.Dependencias {
			if base, ok := huBasenames[dep]; ok {
				depLinks = append(depLinks, base)
			}
		}
		huContent, err := render("historia_usuario.tmpl", huContext{HistoriaUsuario: hu, DepLinks: depLinks})
		if err != nil {
			return "", err
		}
		enlaces := append([]string{
			"10 - Objetivo", "11 - Alcance", "20 - Actores y roles", "30 - Requisitos funcionales",
		}, hu.RequisitosRelacionados...)
		titulo := fmt.Sprintf("%s — Como %s quiero %s", hu.ID, hu.Rol, hu.Necesidad)
		if err := writeNote(filepath.Join(huDir, fname), huContent, hu.ID, "historia-usuario", titulo, enlaces); err != nil {
			return "", err
		}
	}

	// 30 - Requisitos funcionales
	content, err = render("req_funcionales.tmpl", reqFuncionalesContext{RequisitosFuncionales: extraction.RequisitosFuncionales})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "30 - Requisitos funcionales.md"), content,
		"requisitos_funcionales", "requisitos-funcionales", "Requisitos funcionales",
		[]string{"20 - Actores y roles", "31 - Requisitos no funcionales"}); err != nil {
		return "", err
	}

	// 31 - Requisitos no funcionales
	content, err = render("req_no_funcionales.tmpl", reqNoFuncionalesContext{RequisitosNoFuncionales: extraction.RequisitosNoFuncionales})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "31 - Requisitos no funcionales.md"), content,
		"requisitos_no_funcionales", "requisitos-no-funcionales", "Requisitos no funcionales",
		[]string{"30 - Requisitos funcionales", "40 - Restricciones técnicas"}); err != nil {
		return "", err
	}

	// 40 - Restricciones técnicas
	content, err = render("restricciones.tmpl", restriccionesContext{RestriccionesTecnicas: extraction.RestriccionesTecnicas})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "40 - Restricciones técnicas.md"), content,
		"restricciones_tecnicas", "restricciones-tecnicas", "Restricciones técnicas",
		[]string{"31 - Requisitos no funcionales"}); err != nil {
		return "", err
	}

	// 50 - Glosario
	content, err = render("glosario.tmpl", glosarioContext{Glosario: extraction.Glosario})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "50 - Glosario.md"), content,
		"glosario", "glosario", "Glosario", []string{}); err != nil {
		return "", err
	}

	// 60 - Riesgos y supuestos
	content, err = render("riesgos.tmpl", riesgosContext{RiesgosSupuestos: extraction.RiesgosSupuestos})
	if err != nil {
		return "", err
	}
	if err := writeNote(filepath.Join(vaultDir, "60 - Riesgos y supuestos.md"), content,
		"riesgos_supuestos", "riesgos-supuestos", "Riesgos y supuestos",
		[]string{"10 - Objetivo", "11 - Alcance"}); err != nil {
		return "", err
	}

	// manifest.json
	if err := state.AtomicWrite(filepath.Join(vaultDir, "manifest.json"), manifest); err != nil {
		return "", err
	}

	if err := st.MarkDone("generate_vault"); err != nil {
		return "", err
	}

	return vaultDir, nil
}
