// Package extract makes no live Anthropic API call. Instead it does a
// manual hand-off: Prepare writes a self-contained prompt package (system
// instructions + document list + exact target JSON schema) to
// _preprocesamiento/extract_package/PROMPT.md. A human feeds that to a
// Claude Code session and saves its JSON output to
// _preprocesamiento/extraction.json. Run picks that file up, validates it
// via internal/schema, and marks the stage done — or, if the file isn't there yet,
// (re)writes the package and reports "not ready" so the caller can stop
// cleanly instead of erroring.
package extract

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"telar/internal/config"
	"telar/internal/diagnose"
	"telar/internal/promptlib"
	"telar/internal/schema"
	"telar/internal/state"
)

const systemPromptTemplate = `Eres un analista experto en diseño de plataformas tecnológicas y en la redacción de historias de usuario. Se te proporcionan uno o más documentos (pueden incluir texto, imágenes y PDFs) sobre el diseño de una plataforma.

Tu tarea es analizar TODOS los documentos en su totalidad y extraer la información estructurada, escribiendo el resultado como un único archivo JSON en ` + "`_preprocesamiento/extraction.json`" + ` que cumpla exactamente el esquema indicado más abajo.

Idioma de salida: %s. Genera todo el contenido textual en ese idioma. Las claves del esquema y los IDs (HU-XXX, RF-XXX) deben mantenerse tal como están en el esquema.

Instrucciones generales:
- Sintetiza información de TODOS los documentos; no repitas datos.
- Si un campo no tiene información suficiente, usa una cadena vacía o lista vacía.
- Asigna IDs secuenciales: HU-001, HU-002, ... y RF-001, RF-002, ...
- Los campos ` + "`*_relacionados`" + ` deben contener IDs o nombres de entidades existentes en el esquema.
- Sé conciso pero completo; no inventes información que no esté en los documentos.

Reglas INVEST para cada historia de usuario:
- Independiente: minimiza las dependencias entre historias; cuando una dependencia sea inevitable, decláralo en ` + "`dependencias`" + ` (IDs HU-XXX ya definidos) en lugar de fusionar historias.
- Negociable: captura la intención del usuario, no prescripciones de interfaz ("quiero consultar el stock disponible", no "quiero un botón azul en la esquina superior").
- Valiosa: ` + "`beneficio`" + ` debe expresar valor para el usuario o el negocio — nunca reformules el comportamiento del sistema como si fuera un beneficio.
- Estimable: si una historia es demasiado vaga para estimarse, es señal de que debe dividirse o precisarse.
- Pequeña: una capacidad por historia. Divide historias grandes: por paso del flujo de trabajo, por actor, por operación (crear/consultar/editar/eliminar), o por camino feliz vs. manejo de errores.
- Testeable: cada criterio de aceptación debe ser observable y verificable.

Reglas para criterios de aceptación:
- Usa objetos Dado/Cuando/Entonces (Given/When/Then): ` + "`dado`" + ` describe el contexto, ` + "`cuando`" + ` la acción, ` + "`entonces`" + ` el resultado observable.
- Cada historia necesita al menos un criterio de camino feliz y al menos un criterio negativo o de caso borde.
- Sin ambigüedades: prohibido "adecuado", "correcto", "apropiado", "razonable". Describe el comportamiento concreto.
- Usa umbrales medibles cuando los documentos los den ("en menos de 2 segundos", "hasta 100 resultados").

Reglas de persona/actor:
- ` + "`rol`" + ` debe corresponder a un actor definido en ` + "`actores`" + `; asigna ` + "`actor_id`" + ` con el ID de ese actor.
- No uses el genérico "usuario" si los documentos distinguen tipos de actor.

Reglas de prioridad y estimación:
- ` + "`prioridad`" + `: MoSCoW (must/should/could/wont) derivada del énfasis, el alcance y las exclusiones que los documentos declaran.
- ` + "`estimacion`" + `: t-shirt (XS/S/M/L/XL) según la complejidad aparente de la historia.
- Si los documentos no dan señal para priorizar o estimar, deja el campo vacío — no inventes.

Reglas de extracción técnica (` + "`tecnica`" + `):
- Llena ` + "`notas_tecnicas`" + `, ` + "`componentes_afectados`" + `, ` + "`entidades_datos`" + ` y ` + "`dependencias_tecnicas`" + ` SOLO con información presente en los documentos: componentes nombrados, entidades de datos, integraciones, y las restricciones de ` + "`restricciones_tecnicas`" + ` que apliquen a esa historia.
- Nunca inventes un stack tecnológico ni completes estos campos por analogía.`

// Status reports the outcome of Run when extraction.json isn't ready yet.
type Status struct {
	Ready      bool
	PromptPath string
}

// BuiltinTemplate returns the shipped extract system prompt, ignoring any
// internal/promptlib override — what the Library UI (Phase D) shows as
// "builtin_body" for the extract mode.
func BuiltinTemplate() string {
	return systemPromptTemplate
}

// Run checks for a valid _preprocesamiento/extraction.json. If present and
// valid, it validates it and marks the "extract" stage done. If absent, it
// (re)writes the hand-off package and returns Ready=false. conn resolves the
// active vault's internal/promptlib override for the extract prompt, if
// any; nil falls back to the builtin template unconditionally.
func Run(cfg config.PipelineConfig, st *state.Manager, diagnostico []diagnose.Entry, parsedTexts map[string]string, conn *sql.DB) (*schema.ExtraccionDiseno, Status, error) {
	if st.IsDone("extract") {
		log.Println("[extract] already done, loading from disk.")
		data, err := os.ReadFile(cfg.ExtractionPath())
		if err != nil {
			return nil, Status{}, err
		}
		result, err := schema.Validate(data)
		if err != nil {
			return nil, Status{}, fmt.Errorf("extraction.json no longer validates: %w", err)
		}
		return result, Status{Ready: true}, nil
	}

	if data, err := os.ReadFile(cfg.ExtractionPath()); err == nil {
		result, verr := schema.Validate(data)
		if verr != nil {
			return nil, Status{}, fmt.Errorf("%s exists but failed validation: %w", cfg.ExtractionPath(), verr)
		}
		if err := st.MarkDone("extract"); err != nil {
			return nil, Status{}, err
		}
		log.Printf(
			"[extract] done — %d actores, %d HUs, %d RFs.",
			len(result.Actores), len(result.HistoriasUsuario), len(result.RequisitosFuncionales),
		)
		return result, Status{Ready: true}, nil
	}

	promptPath, err := Prepare(cfg, diagnostico, parsedTexts, conn)
	if err != nil {
		return nil, Status{}, err
	}
	log.Printf("[extract] no extraction.json yet — package prepared at %s", promptPath)
	return nil, Status{Ready: false, PromptPath: promptPath}, nil
}

// Prepare writes the hand-off package and returns the prompt file's path.
// conn resolves an active internal/promptlib override for the extract
// prompt, if any; nil (or no override present) uses systemPromptTemplate.
func Prepare(cfg config.PipelineConfig, diagnostico []diagnose.Entry, parsedTexts map[string]string, conn *sql.DB) (string, error) {
	if err := os.MkdirAll(cfg.ExtractPackageDir, 0o755); err != nil {
		return "", err
	}

	template := systemPromptTemplate
	if conn != nil {
		if ov, err := promptlib.Active(conn, promptlib.ModeExtract); err == nil && ov != nil {
			template = ov.Body
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, template, cfg.Language)

	sb.WriteString("\n\n## Documentos a analizar\n\n")
	for _, e := range diagnostico {
		switch e.Route {
		case "native_image":
			fmt.Fprintf(&sb, "- raw_inputs/%s (imagen nativa: analízala directamente)\n", e.File)
		case "native_pdf":
			fmt.Fprintf(&sb, "- raw_inputs/%s (PDF nativo: ábrelo y analízalo directamente — puede contener imágenes o estar escaneado)\n", e.File)
		case "liteparse":
			if _, ok := parsedTexts[e.File]; ok {
				fmt.Fprintf(&sb, "- parsed/%s.txt (texto ya extraído de %s mediante LiteParse)\n", stem(e.File), e.File)
			}
		}
	}

	schemaJSON, err := json.MarshalIndent(schema.JSONSchema, "", "  ")
	if err != nil {
		return "", err
	}

	sb.WriteString("\n## Formato de salida requerido\n\n")
	sb.WriteString("Cuando termines de analizar todos los documentos, escribe un único archivo JSON en:\n\n")
	sb.WriteString("    _preprocesamiento/extraction.json\n\n")
	sb.WriteString("Ese archivo debe cumplir EXACTAMENTE este esquema (mismos nombres de campo y estructura):\n\n")
	sb.WriteString("```json\n")
	sb.Write(schemaJSON)
	sb.WriteString("\n```\n\n")
	sb.WriteString("Analiza todos los documentos anteriores y escribe `_preprocesamiento/extraction.json` con la información estructurada completa del diseño de la plataforma.\n")

	promptPath := filepath.Join(cfg.ExtractPackageDir, "PROMPT.md")
	if err := state.AtomicWriteBytes(promptPath, []byte(sb.String())); err != nil {
		return "", err
	}
	return promptPath, nil
}

func stem(filename string) string {
	ext := filepath.Ext(filename)
	return strings.TrimSuffix(filename, ext)
}
