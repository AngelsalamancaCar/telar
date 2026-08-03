package review

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"telar/internal/promptlib"
)

// PromptInputs supplies whatever prior-mode output exists for a story.
// Every mode degrades gracefully when its input is empty (falls back to the
// story's own fields) rather than hard-requiring a prior mode to have run —
// mirroring storyforge's ai.BuildUserMessage exactly (translate/document/
// edge_cases all fall back to the raw story when extract/validate/translate
// haven't produced anything yet).
type PromptInputs struct {
	ValidateOutput json.RawMessage // latest "validate" output_json, if any
	SpecText       string          // latest "translate" output_text, if any
}

// validateTemplate started as a port of storyforge's validateTemplate
// (backend/internal/ai/prompts.go, 8 dimensions); Phase E added
// criteria_testability and technical_readiness for 10 dimensions / 0-20
// total. Content in Spanish to match internal/extract's hand-off style.
const validateTemplate = `Eres un arquitecto de QA revisando historias de usuario antes de planear el sprint.

Tarea: valida la historia de usuario en JSON a continuación. Responde ÚNICAMENTE con un JSON válido — sin texto adicional, sin bloques de código.

Dimensiones a evaluar (puntúa cada una de 0 a 2): persona_clarity, goal_precision, value_statement, scenario_coverage, nfr_presence, dependency_clarity, scope_definition, estimability, criteria_testability, technical_readiness.

- criteria_testability: ¿cada criterio de aceptación es observable y verificable (idealmente Dado/Cuando/Entonces), sin términos ambiguos como "adecuado" o "correcto"?
- technical_readiness: ¿la información técnica (componentes, entidades, integraciones) alcanza para estimar e implementar sin adivinar?

Esquema de salida:
{
  "total_score": <0-20>,
  "readiness": "ready | needs_refinement | blocked",
  "dimension_scores": { "<dimension>": { "score": <0-2>, "comment": "<breve>" } },
  "blocking_issues": ["<debe resolverse antes del sprint>"],
  "recommended_additions": ["<aclaraciones opcionales>"],
  "rewritten_goal": "<meta reescrita si es ambigua; cadena vacía si no aplica>"
}

Idioma de salida: %s. Comentarios de máximo 12 palabras cada uno.

Cuando termines, guarda el JSON en:

    %s

HISTORIA DE USUARIO (JSON):
%s
`

// translateTemplate ports storyforge's translateTemplate, dropping nothing
// content-wise — the headings are domain-agnostic already.
const translateTemplate = `Eres un ingeniero de software principal escribiendo especificaciones técnicas a partir de historias de usuario validadas.

Tarea: transforma la siguiente historia de usuario (y su validación, si está incluida) en una especificación técnica que otro ingeniero pueda implementar sin pedir aclaraciones. Sé conciso pero completo — apunta a unas 600 palabras. Responde en Markdown puro.

Si la entrada incluye un campo "technical" (componentes afectados, entidades de datos, dependencias técnicas, notas), trátalo como restricciones vinculantes: la especificación debe usar esos componentes y entidades nombrados, no inventar equivalentes nuevos.

Formato de salida (usa exactamente estos encabezados):
## Historia técnica
## Contexto del sistema
## Contrato de interfaz
## Cambios en el modelo de datos
## Lógica de negocio
## Matriz de manejo de errores
## Requisitos no funcionales
## Pruebas de aceptación (técnicas)
## Preguntas abiertas

Idioma de salida: %s.

Cuando termines, guarda el resultado en:

    %s

ENTRADA (historia de usuario, y validación si está disponible):
%s
`

// documentTemplate adapts storyforge's documentTemplate: storyforge always
// hardcodes TypeScript/Express/OpenAPI because it always generates web-app
// code. Telar's stories come from arbitrary platform-design docs with no
// fixed tech stack, so this version stays technology-agnostic — pseudocode
// or whatever stack the spec itself names, never an assumed default.
const documentTemplate = `Eres un ingeniero de software senior implementando una funcionalidad a partir de una especificación técnica. No asumas ningún stack tecnológico específico salvo que la especificación lo indique explícitamente.

Tarea: usando la especificación técnica (o, si no existe, la historia de usuario) a continuación, produce:
1. Un plan de implementación de 3 puntos.
2. Un contrato de interfaz/API en pseudocódigo (o en el lenguaje que indique la especificación), cubriendo el flujo principal y los 3 errores más importantes.
3. La lista de componentes o servicios que cambian.

Mantén la salida total por debajo de 500 líneas. Responde en Markdown, con cada bloque de código etiquetado con su propósito.

Idioma de salida: %s.

Cuando termines, guarda el resultado en:

    %s

ESPECIFICACIÓN TÉCNICA (o historia de usuario si no hay especificación):
%s
`

// edgeCasesTemplate ports storyforge's edgeCasesTemplate verbatim in
// structure — the risk categories are domain-agnostic already.
const edgeCasesTemplate = `Eres un ingeniero de QA con mentalidad de seguridad.

Tarea: a partir de la especificación técnica (o la historia de usuario, si no hay especificación) a continuación, genera un catálogo de los 10 casos borde de mayor riesgo. Las dependencias declaradas de la historia y sus integraciones/dependencias técnicas son fuentes primarias de casos borde — falla parcial, latencia, datos inconsistentes entre sistemas, versiones incompatibles. Responde ÚNICAMENTE con un arreglo JSON válido, sin texto adicional ni bloques de código:

[{ "id": "EC-001", "category": "boundary | security | concurrency | data-quality | integration | performance", "description": "<breve>", "expected": "<comportamiento esperado>", "risk": "low | medium | high | critical", "test_type": "unit | integration | e2e | load | penetration" }]

Idioma de salida: %s.

Cuando termines, guarda el arreglo JSON en:

    %s

ESPECIFICACIÓN TÉCNICA (o historia de usuario si no hay especificación):
%s
`

// builtinTemplates maps each mode to its shipped template — the fallback
// ResolveTemplate uses when a vault has no active internal/promptlib
// override, and what the Library UI (Phase D) shows as "builtin_body".
var builtinTemplates = map[Mode]string{
	ModeValidate:  validateTemplate,
	ModeTranslate: translateTemplate,
	ModeDocument:  documentTemplate,
	ModeEdgeCases: edgeCasesTemplate,
}

// BuiltinTemplate returns mode's shipped template, ignoring any override.
func BuiltinTemplate(mode Mode) string {
	return builtinTemplates[mode]
}

// ResolveTemplate returns the template BuildPrompt should use for mode: the
// vault's active internal/promptlib override if one exists, else the
// builtin. custom reports which one was returned, purely informational.
func ResolveTemplate(conn *sql.DB, mode Mode) (body string, custom bool, err error) {
	ov, err := promptlib.Active(conn, promptlib.Mode(mode))
	if err != nil {
		return "", false, err
	}
	if ov != nil {
		return ov.Body, true, nil
	}
	return builtinTemplates[mode], false, nil
}

// storyJSON renders the fields a separate "extract" mode would have
// produced — telar's ingestion extract stage already filled these directly
// onto the story, so this plays the role storyforge's "story JSON fallback"
// plays when no extract-mode output exists. Phase E's priority/estimate/
// dependencies/technical fields are included when set so every review mode
// sees them.
func storyJSON(s *Story) (json.RawMessage, error) {
	data := map[string]any{
		"hu_id":    s.HUID,
		"persona":  s.Persona,
		"goal":     s.Goal,
		"value":    s.Value,
		"criteria": s.Criteria,
	}
	if s.Priority != "" {
		data["priority"] = s.Priority
	}
	if s.Estimate != "" {
		data["estimate"] = s.Estimate
	}
	// Both columns store JSON blobs; embed them as JSON, not quoted strings.
	if s.Dependencies != "" && s.Dependencies != "[]" && json.Valid([]byte(s.Dependencies)) {
		data["dependencies"] = json.RawMessage(s.Dependencies)
	}
	if s.Technical != "" && s.Technical != "{}" && json.Valid([]byte(s.Technical)) {
		data["technical"] = json.RawMessage(s.Technical)
	}
	return json.MarshalIndent(data, "", "  ")
}

// BuildPrompt assembles the hand-off prompt for mode using template (see
// ResolveTemplate — either the builtin or the vault's active override),
// embedding resultPath so the human (or the Claude Code session they hand
// this to) knows exactly where to save the output — review packages have
// no natural project-relative working directory the way internal/extract's
// do. Every mode's template follows the same 3-verb %s contract (language,
// resultPath, input JSON/text), builtin or overridden alike — see
// internal/promptlib.PlaceholderCounts.
func BuildPrompt(mode Mode, template string, story *Story, inputs PromptInputs, resultPath string) (string, error) {
	sj, err := storyJSON(story)
	if err != nil {
		return "", err
	}

	switch mode {
	case ModeValidate:
		return fmt.Sprintf(template, story.Language, resultPath, string(sj)), nil

	case ModeTranslate:
		input := sj
		if len(inputs.ValidateOutput) > 0 {
			payload := map[string]json.RawMessage{
				"historia_usuario": sj,
				"validacion":       inputs.ValidateOutput,
			}
			body, err := json.MarshalIndent(payload, "", "  ")
			if err != nil {
				return "", err
			}
			input = body
		}
		return fmt.Sprintf(template, story.Language, resultPath, string(input)), nil

	case ModeDocument:
		input := inputs.SpecText
		if strings.TrimSpace(input) == "" {
			input = string(sj)
		}
		return fmt.Sprintf(template, story.Language, resultPath, input), nil

	case ModeEdgeCases:
		input := inputs.SpecText
		if strings.TrimSpace(input) == "" {
			input = string(sj)
		}
		return fmt.Sprintf(template, story.Language, resultPath, input), nil

	default:
		return "", fmt.Errorf("unsupported mode: %q", mode)
	}
}
