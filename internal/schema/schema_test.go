package schema

import "testing"

const validFixture = `{
  "objetivo": "Optimizar la gestión de inventario",
  "alcance": "Incluye el módulo de almacén",
  "limites_exclusiones": "No incluye facturación",
  "actores": [{"id": "A-001", "nombre": "Almacenista", "descripcion": "Gestiona el stock"}],
  "historias_usuario": [{"id": "HU-001", "rol": "almacenista", "necesidad": "ver el stock", "beneficio": "tomar decisiones"}],
  "requisitos_funcionales": [{"id": "RF-001", "descripcion": "El sistema debe mostrar el stock actual"}],
  "requisitos_no_funcionales": [],
  "restricciones_tecnicas": "Debe correr en la nube",
  "glosario": [],
  "riesgos_supuestos": []
}`

func TestValidateAccepts(t *testing.T) {
	result, err := Validate([]byte(validFixture))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.HistoriasUsuario) != 1 || result.HistoriasUsuario[0].ID != "HU-001" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestValidateMissingRequiredField(t *testing.T) {
	data := `{"alcance": "x", "limites_exclusiones": "x", "restricciones_tecnicas": "x"}`
	if _, err := Validate([]byte(data)); err == nil {
		t.Fatal("expected error for missing objetivo")
	}
}

func TestValidateBadHUPattern(t *testing.T) {
	data := `{
		"objetivo": "x", "alcance": "x", "limites_exclusiones": "x", "restricciones_tecnicas": "x",
		"historias_usuario": [{"id": "BAD-1", "rol": "x", "necesidad": "x", "beneficio": "x"}]
	}`
	if _, err := Validate([]byte(data)); err == nil {
		t.Fatal("expected error for malformed HU id")
	}
}

func TestValidateMissingNestedField(t *testing.T) {
	data := `{
		"objetivo": "x", "alcance": "x", "limites_exclusiones": "x", "restricciones_tecnicas": "x",
		"actores": [{"id": "A-001", "nombre": "x"}]
	}`
	if _, err := Validate([]byte(data)); err == nil {
		t.Fatal("expected error for actor missing descripcion")
	}
}

// huFixture wraps one historias_usuario item (raw JSON) in an otherwise
// minimal valid extraction.
func huFixture(huJSON string) string {
	return `{
		"objetivo": "x", "alcance": "x", "limites_exclusiones": "x", "restricciones_tecnicas": "x",
		"actores": [{"id": "A-001", "nombre": "x", "descripcion": "x"}],
		"historias_usuario": [` + huJSON + `]
	}`
}

func TestValidateLegacyStringCriteria(t *testing.T) {
	data := huFixture(`{"id": "HU-001", "rol": "x", "necesidad": "x", "beneficio": "x",
		"criterios_aceptacion": ["puedo ver el stock", {"dado": "hay stock", "cuando": "consulto", "entonces": "lo veo"}]}`)
	result, err := Validate([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	crits := result.HistoriasUsuario[0].CriteriosAceptacion
	if len(crits) != 2 {
		t.Fatalf("expected 2 criteria, got %d", len(crits))
	}
	if crits[0].Entonces != "puedo ver el stock" || crits[0].Dado != "" || crits[0].Cuando != "" {
		t.Errorf("legacy string criterion parsed wrong: %+v", crits[0])
	}
	if crits[1].Dado != "hay stock" || crits[1].Cuando != "consulto" || crits[1].Entonces != "lo veo" {
		t.Errorf("object criterion parsed wrong: %+v", crits[1])
	}
}

func TestCriterioLine(t *testing.T) {
	full := CriterioAceptacion{Dado: "hay stock", Cuando: "consulto", Entonces: "lo veo"}
	if got := full.Line(); got != "Dado hay stock, cuando consulto, entonces lo veo" {
		t.Errorf("Line() = %q", got)
	}
	plain := CriterioAceptacion{Entonces: "puedo ver el stock"}
	if got := plain.Line(); got != "puedo ver el stock" {
		t.Errorf("Line() = %q", got)
	}
}

func TestValidateV2FieldsAccepted(t *testing.T) {
	data := `{
		"objetivo": "x", "alcance": "x", "limites_exclusiones": "x", "restricciones_tecnicas": "x",
		"actores": [{"id": "A-001", "nombre": "x", "descripcion": "x"}],
		"historias_usuario": [
			{"id": "HU-001", "actor_id": "A-001", "rol": "x", "necesidad": "x", "beneficio": "x",
			 "prioridad": "must", "estimacion": "M", "dependencias": ["HU-002"],
			 "tecnica": {"notas_tecnicas": "usa la API interna", "componentes_afectados": ["inventario"],
			             "entidades_datos": ["Producto"], "dependencias_tecnicas": ["SAP"]}},
			{"id": "HU-002", "rol": "x", "necesidad": "x", "beneficio": "x"}
		]
	}`
	result, err := Validate([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hu := result.HistoriasUsuario[0]
	if hu.Prioridad != "must" || hu.Estimacion != "M" || hu.ActorID != "A-001" {
		t.Errorf("v2 fields not carried: %+v", hu)
	}
	if hu.Tecnica.Empty() {
		t.Error("tecnica should not be empty")
	}
}

func TestValidateRejectsBadEnums(t *testing.T) {
	cases := map[string]string{
		"prioridad":  huFixture(`{"id": "HU-001", "rol": "x", "necesidad": "x", "beneficio": "x", "prioridad": "urgent"}`),
		"estimacion": huFixture(`{"id": "HU-001", "rol": "x", "necesidad": "x", "beneficio": "x", "estimacion": "XXL"}`),
	}
	for name, data := range cases {
		if _, err := Validate([]byte(data)); err == nil {
			t.Errorf("expected error for invalid %s", name)
		}
	}
}

func TestValidateRejectsDanglingReferences(t *testing.T) {
	cases := map[string]string{
		"dependencia inexistente": huFixture(`{"id": "HU-001", "rol": "x", "necesidad": "x", "beneficio": "x", "dependencias": ["HU-099"]}`),
		"dependencia malformada":  huFixture(`{"id": "HU-001", "rol": "x", "necesidad": "x", "beneficio": "x", "dependencias": ["RF-001"]}`),
		"dependencia a sí misma":  huFixture(`{"id": "HU-001", "rol": "x", "necesidad": "x", "beneficio": "x", "dependencias": ["HU-001"]}`),
		"actor inexistente":       huFixture(`{"id": "HU-001", "actor_id": "A-999", "rol": "x", "necesidad": "x", "beneficio": "x"}`),
	}
	for name, data := range cases {
		if _, err := Validate([]byte(data)); err == nil {
			t.Errorf("expected error for %s", name)
		}
	}
}
