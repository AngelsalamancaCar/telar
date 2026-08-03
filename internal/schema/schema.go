// Package schema is the structured shape of a platform design extraction,
// plus its validation, plus the JSON Schema used both to instruct the manual
// extraction hand-off (see internal/extract) and to document the expected
// shape here.
//
// Note the deliberate mismatch between the two: JSONSchema lists all 10
// top-level fields as "required", while Validate only rejects 4 of them
// (objetivo, alcance, limites_exclusiones, restricciones_tecnicas); every
// list field is allowed to be absent and defaults to []. The schema is what
// gets shown to whoever writes the extraction, so it asks for everything to
// encourage completeness; Validate is the actual gate, and is lenient so a
// design document that genuinely has no glossary or no risks still ingests.
// Keep them out of sync on purpose — don't "fix" one to match the other.
package schema

import (
	"encoding/json"
	"fmt"
	"regexp"
)

type Actor struct {
	ID          string `json:"id"`
	Nombre      string `json:"nombre"`
	Descripcion string `json:"descripcion"`
}

// CriterioAceptacion is one Given/When/Then acceptance criterion (story
// structure v2). Legacy v1 extractions carried plain strings; UnmarshalJSON
// keeps accepting those by landing the string in Entonces.
type CriterioAceptacion struct {
	Dado     string `json:"dado"`     // Given
	Cuando   string `json:"cuando"`   // When
	Entonces string `json:"entonces"` // Then
}

// UnmarshalJSON accepts either the v2 object form or a bare v1 string (which
// lands in Entonces with Dado/Cuando empty), so old extraction.json files
// keep validating.
func (c *CriterioAceptacion) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*c = CriterioAceptacion{Entonces: s}
		return nil
	}
	type plain CriterioAceptacion // avoid recursing into this method
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*c = CriterioAceptacion(p)
	return nil
}

// Line renders the criterion as a single prose line — the format the
// stories table's `criteria` text column and review prompts consume.
func (c CriterioAceptacion) Line() string {
	if c.Dado == "" && c.Cuando == "" {
		return c.Entonces
	}
	return "Dado " + c.Dado + ", cuando " + c.Cuando + ", entonces " + c.Entonces
}

// AspectosTecnicos carries the technical fields extracted for one story —
// only ever filled from information actually present in the source docs.
type AspectosTecnicos struct {
	NotasTecnicas        string   `json:"notas_tecnicas"`
	ComponentesAfectados []string `json:"componentes_afectados"`
	EntidadesDatos       []string `json:"entidades_datos"`
	DependenciasTecnicas []string `json:"dependencias_tecnicas"` // libs, services, integrations
}

// Empty reports whether every field is unset — used by the vault template
// to omit the "Aspectos técnicos" section entirely.
func (a AspectosTecnicos) Empty() bool {
	return a.NotasTecnicas == "" && len(a.ComponentesAfectados) == 0 &&
		len(a.EntidadesDatos) == 0 && len(a.DependenciasTecnicas) == 0
}

type HistoriaUsuario struct {
	ID                     string               `json:"id"`
	ActorID                string               `json:"actor_id"` // must match an Actores id
	Rol                    string               `json:"rol"`
	Necesidad              string               `json:"necesidad"`
	Beneficio              string               `json:"beneficio"`
	Prioridad              string               `json:"prioridad"`    // must|should|could|wont
	Estimacion             string               `json:"estimacion"`   // XS|S|M|L|XL
	Dependencias           []string             `json:"dependencias"` // HU-XXX ids
	CriteriosAceptacion    []CriterioAceptacion `json:"criterios_aceptacion"`
	RequisitosRelacionados []string             `json:"requisitos_relacionados"`
	Tecnica                AspectosTecnicos     `json:"tecnica"`
}

type RequisitoFuncional struct {
	ID                  string   `json:"id"`
	Descripcion         string   `json:"descripcion"`
	ActoresRelacionados []string `json:"actores_relacionados"`
}

type RequisitoNoFuncional struct {
	ID          string `json:"id"`
	Categoria   string `json:"categoria"`
	Descripcion string `json:"descripcion"`
}

type EntradaGlosario struct {
	Termino    string `json:"termino"`
	Definicion string `json:"definicion"`
}

type RiesgoSupuesto struct {
	Tipo        string `json:"tipo"`
	Descripcion string `json:"descripcion"`
}

type ExtraccionDiseno struct {
	Objetivo                string                 `json:"objetivo"`
	Alcance                 string                 `json:"alcance"`
	LimitesExclusiones      string                 `json:"limites_exclusiones"`
	Actores                 []Actor                `json:"actores"`
	HistoriasUsuario        []HistoriaUsuario      `json:"historias_usuario"`
	RequisitosFuncionales   []RequisitoFuncional   `json:"requisitos_funcionales"`
	RequisitosNoFuncionales []RequisitoNoFuncional `json:"requisitos_no_funcionales"`
	RestriccionesTecnicas   string                 `json:"restricciones_tecnicas"`
	Glosario                []EntradaGlosario      `json:"glosario"`
	RiesgosSupuestos        []RiesgoSupuesto       `json:"riesgos_supuestos"`
}

var (
	huIDPattern = regexp.MustCompile(`^HU-\d{3}$`)
	rfIDPattern = regexp.MustCompile(`^RF-\d{3}$`)

	// v2 enums — empty is always allowed (fields are encouraged, not gated).
	validPrioridad  = map[string]bool{"must": true, "should": true, "could": true, "wont": true}
	validEstimacion = map[string]bool{"XS": true, "S": true, "M": true, "L": true, "XL": true}
)

// Validate parses data and enforces: objetivo/alcance/limites_exclusiones/
// restricciones_tecnicas must be present (see the package comment on why
// only these four); every object in actores/historias_usuario/etc. must
// carry its own required string fields; HU-/RF- ids must match their fixed
// patterns.
func Validate(data []byte) (*ExtraccionDiseno, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	for _, key := range []string{"objetivo", "alcance", "limites_exclusiones", "restricciones_tecnicas"} {
		if _, ok := raw[key]; !ok {
			return nil, fmt.Errorf("missing required field %q", key)
		}
	}

	var result ExtraccionDiseno
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("does not match the expected schema: %w", err)
	}

	if err := validateItems(raw["actores"], "actores", "id", "nombre", "descripcion"); err != nil {
		return nil, err
	}
	for i, a := range result.Actores {
		if a.ID == "" || a.Nombre == "" || a.Descripcion == "" {
			return nil, fmt.Errorf("actores[%d]: missing required field", i)
		}
	}

	if err := validateItems(raw["historias_usuario"], "historias_usuario", "id", "rol", "necesidad", "beneficio"); err != nil {
		return nil, err
	}
	huIDs := make(map[string]bool, len(result.HistoriasUsuario))
	for _, hu := range result.HistoriasUsuario {
		huIDs[hu.ID] = true
	}
	actorIDs := make(map[string]bool, len(result.Actores))
	for _, a := range result.Actores {
		actorIDs[a.ID] = true
	}
	for i, hu := range result.HistoriasUsuario {
		if !huIDPattern.MatchString(hu.ID) {
			return nil, fmt.Errorf("historias_usuario[%d]: id %q does not match pattern HU-\\d{3}", i, hu.ID)
		}
		if hu.Prioridad != "" && !validPrioridad[hu.Prioridad] {
			return nil, fmt.Errorf("historias_usuario[%d]: prioridad %q is not one of must|should|could|wont", i, hu.Prioridad)
		}
		if hu.Estimacion != "" && !validEstimacion[hu.Estimacion] {
			return nil, fmt.Errorf("historias_usuario[%d]: estimacion %q is not one of XS|S|M|L|XL", i, hu.Estimacion)
		}
		if hu.ActorID != "" && !actorIDs[hu.ActorID] {
			return nil, fmt.Errorf("historias_usuario[%d]: actor_id %q does not match any actores id", i, hu.ActorID)
		}
		for _, dep := range hu.Dependencias {
			if !huIDPattern.MatchString(dep) {
				return nil, fmt.Errorf("historias_usuario[%d]: dependencia %q does not match pattern HU-\\d{3}", i, dep)
			}
			if !huIDs[dep] {
				return nil, fmt.Errorf("historias_usuario[%d]: dependencia %q references a nonexistent historia", i, dep)
			}
			if dep == hu.ID {
				return nil, fmt.Errorf("historias_usuario[%d]: dependencia %q references itself", i, dep)
			}
		}
	}

	if err := validateItems(raw["requisitos_funcionales"], "requisitos_funcionales", "id", "descripcion"); err != nil {
		return nil, err
	}
	for i, rf := range result.RequisitosFuncionales {
		if !rfIDPattern.MatchString(rf.ID) {
			return nil, fmt.Errorf("requisitos_funcionales[%d]: id %q does not match pattern RF-\\d{3}", i, rf.ID)
		}
	}

	if err := validateItems(raw["requisitos_no_funcionales"], "requisitos_no_funcionales", "id", "categoria", "descripcion"); err != nil {
		return nil, err
	}
	if err := validateItems(raw["glosario"], "glosario", "termino", "definicion"); err != nil {
		return nil, err
	}
	if err := validateItems(raw["riesgos_supuestos"], "riesgos_supuestos", "tipo", "descripcion"); err != nil {
		return nil, err
	}

	return &result, nil
}

// validateItems checks that every element of the JSON array at key (if
// present) carries all of requiredFields as present keys.
func validateItems(rawArray json.RawMessage, key string, requiredFields ...string) error {
	if rawArray == nil {
		return nil
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(rawArray, &items); err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	for i, item := range items {
		for _, field := range requiredFields {
			if _, ok := item[field]; !ok {
				return fmt.Errorf("%s[%d]: missing required field %q", key, i, field)
			}
		}
	}
	return nil
}

// JSONSchema tells the manual extraction agent exactly what shape to
// produce. Its "required" list is intentionally stricter than Validate —
// see the package comment.
var JSONSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"objetivo": map[string]any{
			"type":        "string",
			"description": "Objetivo principal de la plataforma.",
		},
		"alcance": map[string]any{
			"type":        "string",
			"description": "Qué está incluido y excluido en el alcance.",
		},
		"limites_exclusiones": map[string]any{
			"type":        "string",
			"description": "Límites explícitos y exclusiones del sistema.",
		},
		"actores": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":          map[string]any{"type": "string"},
					"nombre":      map[string]any{"type": "string"},
					"descripcion": map[string]any{"type": "string"},
				},
				"required": []string{"id", "nombre", "descripcion"},
			},
		},
		"historias_usuario": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "pattern": "HU-\\d{3}"},
					"actor_id": map[string]any{
						"type":        "string",
						"description": "ID del actor (de la lista actores) al que corresponde el rol. Vacío solo si ningún actor definido aplica.",
					},
					"rol":       map[string]any{"type": "string"},
					"necesidad": map[string]any{"type": "string"},
					"beneficio": map[string]any{"type": "string"},
					"prioridad": map[string]any{
						"type":        "string",
						"enum":        []string{"must", "should", "could", "wont", ""},
						"description": "Prioridad MoSCoW derivada del énfasis y alcance de los documentos. Deja vacío si los documentos no dan señal — no inventes.",
					},
					"estimacion": map[string]any{
						"type":        "string",
						"enum":        []string{"XS", "S", "M", "L", "XL", ""},
						"description": "Estimación t-shirt según la complejidad aparente. Deja vacío si no hay señal suficiente.",
					},
					"dependencias": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "pattern": "HU-\\d{3}"},
						"description": "IDs de otras historias que deben completarse antes que ésta. Minimiza dependencias (INVEST: independiente); lista solo las inevitables.",
					},
					"criterios_aceptacion": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"dado":     map[string]any{"type": "string", "description": "Contexto/estado inicial (Given)."},
								"cuando":   map[string]any{"type": "string", "description": "Acción del actor (When)."},
								"entonces": map[string]any{"type": "string", "description": "Resultado observable y verificable (Then)."},
							},
							"required": []string{"dado", "cuando", "entonces"},
						},
						"description": "Criterios Dado/Cuando/Entonces. Cada historia necesita al menos un criterio de camino feliz y uno negativo o de borde.",
					},
					"requisitos_relacionados": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"tecnica": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"notas_tecnicas": map[string]any{
								"type":        "string",
								"description": "Restricciones o consideraciones técnicas de los documentos que aplican a esta historia.",
							},
							"componentes_afectados": map[string]any{
								"type":        "array",
								"items":       map[string]any{"type": "string"},
								"description": "Componentes o módulos nombrados en los documentos que esta historia toca.",
							},
							"entidades_datos": map[string]any{
								"type":        "array",
								"items":       map[string]any{"type": "string"},
								"description": "Entidades de datos nombradas en los documentos que esta historia lee o modifica.",
							},
							"dependencias_tecnicas": map[string]any{
								"type":        "array",
								"items":       map[string]any{"type": "string"},
								"description": "Librerías, servicios o integraciones externas que los documentos mencionan para esta historia.",
							},
						},
						"description": "Solo información técnica realmente presente en los documentos — nunca inventes un stack.",
					},
				},
				"required": []string{"id", "rol", "necesidad", "beneficio"},
			},
		},
		"requisitos_funcionales": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":                   map[string]any{"type": "string", "pattern": "RF-\\d{3}"},
					"descripcion":          map[string]any{"type": "string"},
					"actores_relacionados": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				"required": []string{"id", "descripcion"},
			},
		},
		"requisitos_no_funcionales": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":          map[string]any{"type": "string"},
					"categoria":   map[string]any{"type": "string"},
					"descripcion": map[string]any{"type": "string"},
				},
				"required": []string{"id", "categoria", "descripcion"},
			},
		},
		"restricciones_tecnicas": map[string]any{
			"type":        "string",
			"description": "Restricciones técnicas del sistema.",
		},
		"glosario": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"termino":    map[string]any{"type": "string"},
					"definicion": map[string]any{"type": "string"},
				},
				"required": []string{"termino", "definicion"},
			},
		},
		"riesgos_supuestos": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tipo":        map[string]any{"type": "string"},
					"descripcion": map[string]any{"type": "string"},
				},
				"required": []string{"tipo", "descripcion"},
			},
		},
	},
	"required": []string{
		"objetivo", "alcance", "limites_exclusiones", "actores", "historias_usuario",
		"requisitos_funcionales", "requisitos_no_funcionales", "restricciones_tecnicas",
		"glosario", "riesgos_supuestos",
	},
}
