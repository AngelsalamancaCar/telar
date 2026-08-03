package vault

import (
	"embed"
	"fmt"
	"strings"
	"text/template"

	"telar/internal/schema"
)

//go:embed templates/*.tmpl
var templatesFS embed.FS

var tmpl = template.Must(template.New("vault").Funcs(template.FuncMap{
	"truncate":   jinjaTruncate,
	"wikilinks":  wikilinks,
	"yamlEscape": yamlEscape,
	"join":       strings.Join,
}).ParseFS(templatesFS, "templates/*.tmpl"))

// yamlEscape double-quotes a free-prose string for a YAML frontmatter value,
// escaping backslashes and double quotes — the only two characters YAML
// double-quoted style needs escaped for the values we write. scan.go's
// hand-rolled frontmatter reader unquotes the same two.
func yamlEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// jinjaTruncate backs the templates' `truncate` func. Named for the Jinja2
// filter whose semantics it implements — truncate(length, killwords=True,
// end), leeway=5 — because the templates were written against those:
// a string no more than length+leeway runes long is returned unchanged;
// otherwise it's cut to length-len(end) runes and end is appended. The
// leeway is what stops a barely-over-length title from being truncated to
// gain a single character.
func jinjaTruncate(s string, length int, end string) string {
	const leeway = 5
	runes := []rune(s)
	if len(runes) <= length+leeway {
		return s
	}
	cut := length - len([]rune(end))
	if cut < 0 {
		cut = 0
	}
	if cut > len(runes) {
		cut = len(runes)
	}
	return string(runes[:cut]) + end
}

// wikilinks renders ids as "[[prefix#id]]" wikilinks joined by ", ",
// replicating the `{% if not loop.last %}, {% endif %}` join Jinja can't
// express as a Go template action.
func wikilinks(prefix string, ids []string) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("[[%s#%s]]", prefix, id)
	}
	return strings.Join(parts, ", ")
}

type indiceContext struct {
	Titulo           string
	HistoriasUsuario []schema.HistoriaUsuario
}

// huContext feeds historia_usuario.tmpl: the story itself plus the resolved
// note basenames (no .md) of its dependency HUs, so the template can render
// real [[wikilinks]] — dependency ids alone don't match note filenames.
type huContext struct {
	schema.HistoriaUsuario
	DepLinks []string
}

type actoresContext struct{ Actores []schema.Actor }
type alcanceContext struct{ Alcance string }
type glosarioContext struct{ Glosario []schema.EntradaGlosario }
type limitesContext struct{ LimitesExclusiones string }
type objetivoContext struct{ Objetivo string }
type reqFuncionalesContext struct{ RequisitosFuncionales []schema.RequisitoFuncional }
type reqNoFuncionalesContext struct{ RequisitosNoFuncionales []schema.RequisitoNoFuncional }
type restriccionesContext struct{ RestriccionesTecnicas string }
type riesgosContext struct{ RiesgosSupuestos []schema.RiesgoSupuesto }

func render(name string, data any) (string, error) {
	var sb strings.Builder
	if err := tmpl.ExecuteTemplate(&sb, name, data); err != nil {
		return "", fmt.Errorf("render %s: %w", name, err)
	}
	return sb.String(), nil
}
