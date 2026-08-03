package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telar/internal/config"
	"telar/internal/schema"
	"telar/internal/state"
)

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"almacenista":             "almacenista",
		"Gestión de Inventario!!": "Gestión-de-Inventario",
		"  espacios raros  ":      "espacios-raros",
		strings.Repeat("a", 70):   strings.Repeat("a", 60),
	}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlatformName(t *testing.T) {
	cases := []struct {
		objetivo string
		want     string
	}{
		{"Optimizar la gestión de inventario en bodega", "Optimizar-La-Gestión-De"},
		{"123 Optimizar la gestión", "Optimizar-La-Gestión"},
		{"GESTIÓN ágil de stock", "Gestión-Ágil-De-Stock"},
		{"123 456", "Plataforma"},
		{"", "Plataforma"},
	}
	for _, c := range cases {
		extraction := &schema.ExtraccionDiseno{Objetivo: c.objetivo}
		if got := PlatformName(extraction); got != c.want {
			t.Errorf("PlatformName(%q) = %q, want %q", c.objetivo, got, c.want)
		}
	}
}

func TestJinjaTruncate(t *testing.T) {
	cases := []struct {
		s      string
		length int
		want   string
	}{
		{"almacenista", 40, "almacenista"},                             // within leeway, unchanged
		{strings.Repeat("x", 45), 40, strings.Repeat("x", 45)},         // exactly length+leeway, unchanged
		{strings.Repeat("x", 46), 40, strings.Repeat("x", 37) + "..."}, // over leeway, cut to length-len(end)
	}
	for _, c := range cases {
		if got := jinjaTruncate(c.s, c.length, "..."); got != c.want {
			t.Errorf("jinjaTruncate(%q, %d) = %q, want %q", c.s, c.length, got, c.want)
		}
	}
}

func TestWikilinks(t *testing.T) {
	if got := wikilinks("20 - Actores y roles", nil); got != "" {
		t.Errorf("wikilinks(nil) = %q, want empty", got)
	}
	if got := wikilinks("20 - Actores y roles", []string{"A-001"}); got != "[[20 - Actores y roles#A-001]]" {
		t.Errorf("wikilinks(1) = %q", got)
	}
	want := "[[20 - Actores y roles#A-001]], [[20 - Actores y roles#A-002]]"
	if got := wikilinks("20 - Actores y roles", []string{"A-001", "A-002"}); got != want {
		t.Errorf("wikilinks(2) = %q, want %q", got, want)
	}
}

func fixtureExtraction() *schema.ExtraccionDiseno {
	return &schema.ExtraccionDiseno{
		Objetivo:           "Optimizar la gestión de inventario",
		Alcance:            "Incluye el módulo de almacén",
		LimitesExclusiones: "No incluye facturación",
		Actores: []schema.Actor{
			{ID: "A-001", Nombre: "Almacenista", Descripcion: "Gestiona el stock"},
		},
		HistoriasUsuario: []schema.HistoriaUsuario{
			{
				ID: "HU-001", ActorID: "A-001", Rol: "almacenista", Necesidad: "ver el stock", Beneficio: "tomar decisiones",
				Prioridad: "must", Estimacion: "M",
				CriteriosAceptacion: []schema.CriterioAceptacion{
					{Dado: "que hay stock cargado", Cuando: "consulto el inventario", Entonces: "veo la cantidad disponible"},
					{Entonces: "Ver cantidad disponible"},
				},
				RequisitosRelacionados: []string{"RF-001"},
				Tecnica: schema.AspectosTecnicos{
					NotasTecnicas:        "Debe usar la API de inventario existente",
					ComponentesAfectados: []string{"inventario", "reportes"},
					EntidadesDatos:       []string{"Producto"},
					DependenciasTecnicas: []string{"SAP"},
				},
			},
			{
				ID: "HU-002", Rol: "gerente", Necesidad: "ver reportes", Beneficio: "decidir compras",
				Dependencias: []string{"HU-001"},
			},
		},
		RequisitosFuncionales: []schema.RequisitoFuncional{
			{ID: "RF-001", Descripcion: "El sistema debe mostrar el stock actual", ActoresRelacionados: []string{"A-001"}},
		},
		RequisitosNoFuncionales: []schema.RequisitoNoFuncional{
			{ID: "RNF-001", Categoria: "rendimiento", Descripcion: "Debe responder en menos de 1s"},
		},
		RestriccionesTecnicas: "Debe correr en la nube",
		Glosario: []schema.EntradaGlosario{
			{Termino: "SKU", Definicion: "Identificador único de producto"},
		},
		RiesgosSupuestos: []schema.RiesgoSupuesto{
			{Tipo: "riesgo", Descripcion: "Conectividad inestable en bodega"},
		},
	}
}

func TestRun(t *testing.T) {
	inputDir := t.TempDir()
	outputBase := t.TempDir()

	cfg := config.NewPipelineConfig(inputDir, "es")
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(cfg.StatePath())
	if err != nil {
		t.Fatal(err)
	}

	vaultDir, err := Run(cfg, st, fixtureExtraction(), outputBase)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	wantVaultDir := filepath.Join(outputBase, "Plataforma-Optimizar-La-Gestión-De")
	if vaultDir != wantVaultDir {
		t.Fatalf("vaultDir = %q, want %q", vaultDir, wantVaultDir)
	}

	wantFiles := []string{
		"00 - Índice (MOC).md",
		"10 - Objetivo.md",
		"11 - Alcance.md",
		"12 - Límites y exclusiones.md",
		"20 - Actores y roles.md",
		"21 - Historias de usuario/HU-001 - almacenista.md",
		"21 - Historias de usuario/HU-002 - gerente.md",
		"30 - Requisitos funcionales.md",
		"31 - Requisitos no funcionales.md",
		"40 - Restricciones técnicas.md",
		"50 - Glosario.md",
		"60 - Riesgos y supuestos.md",
		"manifest.json",
	}
	for _, f := range wantFiles {
		if _, err := os.Stat(filepath.Join(vaultDir, f)); err != nil {
			t.Errorf("expected file %s: %v", f, err)
		}
	}

	manifestData, err := os.ReadFile(filepath.Join(vaultDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest []map[string]any
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest) != len(wantFiles)-1 { // manifest.json itself isn't an entry
		t.Errorf("manifest has %d entries, want %d", len(manifest), len(wantFiles)-1)
	}
	for _, key := range []string{"id", "tipo", "ruta", "titulo", "enlaces"} {
		if _, ok := manifest[0][key]; !ok {
			t.Errorf("manifest entry missing key %q", key)
		}
	}

	if !st.IsDone("generate_vault") {
		t.Error("expected generate_vault stage marked done")
	}

	// v2 note shape: frontmatter carries the machine-readable fields,
	// criteria render as Gherkin bullets, technical section + dependency
	// links present.
	hu1, err := os.ReadFile(filepath.Join(vaultDir, "21 - Historias de usuario", "HU-001 - almacenista.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"id: HU-001",
		"actor: A-001",
		`rol: "almacenista"`,
		`necesidad: "ver el stock"`,
		`beneficio: "tomar decisiones"`,
		"prioridad: must",
		"estimacion: M",
		"- **Dado** que hay stock cargado **Cuando** consulto el inventario **Entonces** veo la cantidad disponible",
		"- Ver cantidad disponible",
		"## Aspectos técnicos",
		"**Notas:** Debe usar la API de inventario existente",
		"**Componentes afectados:** inventario, reportes",
		"**Entidades de datos:** Producto",
		"**Dependencias técnicas:** SAP",
	} {
		if !strings.Contains(string(hu1), want) {
			t.Errorf("HU-001 note missing %q:\n%s", want, hu1)
		}
	}

	hu2, err := os.ReadFile(filepath.Join(vaultDir, "21 - Historias de usuario", "HU-002 - gerente.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"dependencias: [HU-001]",
		"- Depende de: [[21 - Historias de usuario/HU-001 - almacenista]]",
	} {
		if !strings.Contains(string(hu2), want) {
			t.Errorf("HU-002 note missing %q:\n%s", want, hu2)
		}
	}
	if strings.Contains(string(hu2), "## Aspectos técnicos") {
		t.Errorf("HU-002 has no technical info; section should be omitted:\n%s", hu2)
	}

	// Re-running with the stage already done should short-circuit without error.
	vaultDir2, err := Run(cfg, st, fixtureExtraction(), outputBase)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if vaultDir2 != vaultDir {
		t.Fatalf("second Run vaultDir = %q, want %q", vaultDir2, vaultDir)
	}
}
