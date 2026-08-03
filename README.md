# Telar — Platform Design Analyzer

> **[English](#english) · [Español](#español)**

---

## English

Telar turns platform design documents (PDFs, DOCX, images) into a new, interconnected folder of `[[wikilinks]]` notes inside an existing Obsidian vault, plus a `manifest.json` for downstream use. It also runs each extracted user story through a local review pipeline (validate → spec → code → edge cases), writing those outputs back into the same vault.

A single local Go binary, no Python/pip/venv required. Every vault gets its own local database (`<vault>/.telar/telar.db`) — nothing is shared between vaults, and nothing leaves your machine.

```bash
go run ./cmd/telar
# → opens http://127.0.0.1:8787 in your browser
```

The UI is in Spanish and has three pages — **Ingesta**, **Pipeline**, **Biblioteca** — reachable by hash URL (`#/ingest`, `#/pipeline`, `#/story/<id>`, `#/library`), so reloads and back/forward keep your place.

### Ingest

On the **Ingesta** page: point it at your documents folder and your existing Obsidian vault, pick an output language, and click **Run pipeline**.

As soon as you choose an input folder, Telar previews it — a read-only table of every document and the route it will take (native image, native PDF, LiteParse, unsupported) before anything is written. Past runs show up under **Recientes** (last 8, deduped by input+vault pair); clicking one refills the form. The run itself is asynchronous: the request returns immediately and a stage tracker shows each of the six stages as pending / running / done / waiting / error while it works.

**One manual step:** the extraction stage doesn't call the Claude API directly. It writes a hand-off package to `<input>/_preprocesamiento/extract_package/PROMPT.md` and pauses. The UI shows that prompt inline with a copy button — including a ready-made "act as a Claude Code agent, read this file, save the result there" instruction — so you can run it in a separate Claude Code session. Save the result to `<input>/_preprocesamiento/extraction.json` and click **Continue pipeline** to finish; the UI notices the result file on its own. This is a deliberate design choice, not a missing feature.

### Pipeline board & vaults

The **Pipeline** page is a kanban board (Draft / Validated / Spec ready) of every user story (HU) in the currently selected vault. Each vault has its own local database, so switching vaults switches the whole board. A filter bar (text search, plus a platform selector once more than one platform is present) and a sortable list view sit on top of the board.

The first time you open Pipeline, pick a vault folder — it's remembered as the default and reopens automatically on the next launch. Getting stories into the board doesn't require a fresh ingest run: if the vault already has `Plataforma-<name>/` folders in it (from a previous run, or hand-maintained), click **Escanear** to read their HU notes straight into the board. Re-scanning refreshes each story's content without clobbering its review status or stored outputs, so hand-editing notes in Obsidian and re-scanning is a supported workflow. Running Ingest against a vault also scans it automatically afterward, and makes it the active/default vault going forward.

Opening a story gives you four tabs — **Validar / Spec / Code / Edge cases** — each following the same hand-off pattern as extraction: click to generate a prompt package, run it elsewhere, save the result, click again to pick it up. Validation scores the story across 10 dimensions (0–20); spec, code, and edge-case outputs render as formatted markdown with a toggle back to the raw text. Completed outputs are written back into the vault alongside the original notes (`70 - Validación de historias/`, `71 - Especificaciones técnicas/`, `72 - Documentación técnica/`, `73 - Casos borde/`), and tracked in `manifest.json`.

Stories carry more than the `Como X quiero Y para Z` sentence: an actor, a MoSCoW priority, a t-shirt estimate, dependencies on other HUs, Given/When/Then acceptance criteria, and a technical-aspects block. All of it is optional — extractions written before these fields existed keep working unchanged.

### Prompt library

The **Biblioteca** page shows all five hand-off prompts Telar ships with (extract, validate, translate, document, edge cases). Each can be read, copied, and overridden per vault: save your own body and every package generated from then on uses it. Edits are append-only, so previous versions stay browsable under **Historial**, and reverting drops back to the built-in template. `%s` substitution points are highlighted while editing and the expected count is enforced on save, so an override can't silently break package generation.

The same page lists recent completed review hand-offs (up to 100), each linking back to the prompt package it came from.

### Requirements

- Go 1.26+
- The [`lit`](https://github.com/run-llama/liteparse) binary (LiteParse's standalone CLI) for local PDF/DOCX text extraction. If `--lit-bin` isn't given, Telar downloads the matching release binary into `~/.cache/telar/bin/lit` on first run.
- LibreOffice installed locally (`lit` shells out to it for DOCX conversion)
- `poppler-utils` (`pdfinfo`, `pdftotext`, `pdfimages`) installed locally — used to detect scanned/image-heavy PDFs
- Node.js — **only** if you change the frontend (see [Frontend](#frontend)). The bundled UI is committed, so building and running Telar needs no Node toolchain.

### Building

```bash
go build ./...                # check everything compiles
go build -o telar ./cmd/telar # build a binary for your current OS/arch

go run ./cmd/telar [--port 8787] [--lit-bin /path/to/lit] [--vault /path/to/obsidian/vault] [--no-open]
```

`--vault` opens that folder on startup instead of the persisted default (see [Pipeline board & vaults](#pipeline-board--vaults)).

To cross-compile binaries for other platforms (Linux/macOS, amd64/arm64, plus Windows amd64) into `dist/`:

```bash
make dist
```

No CGO is involved (`modernc.org/sqlite` is pure Go), so this needs no cross-compiler toolchain. Note that `make dist` and `make build` rebuild the UI first, so those two targets do need Node; plain `go build ./...` does not.

### Frontend

The UI source is React + [esbuild](https://esbuild.github.io/) under `web/src/`, bundled into the committed `internal/server/web/app.js` which the Go binary embeds. Fonts, the icon sprite, and `marked` are vendored and pinned — the served page loads nothing from a CDN.

```bash
make ui       # npm install + bundle web/src → internal/server/web/app.js
```

Commit the regenerated `app.js` along with your source change. UI chrome strings live in one place (`web/src/strings.js`).

### Document routing

| Input | Condition | Route |
|---|---|---|
| PNG / JPG | — | Native image block → Claude vision |
| PDF | Contains images or scanned | Native PDF block → Claude vision |
| PDF | Text-only | LiteParse (local) |
| DOCX | — | LiteParse (local) |

### Output

Telar produces a single new folder **inside your existing Obsidian vault**. Nothing else in your vault is touched.

```
your-obsidian-vault/
  ... (existing notes untouched)
  .telar/                                  ← telar's own bookkeeping, not a vault note
    telar.db                                 (stories/story_outputs/prompt_overrides — see Pipeline board & vaults)
    review_packages/                         (hand-off prompt packages for the review pipeline)
  Plataforma-[name]/                       ← new folder created here
    00 - Índice (MOC).md
    10 - Objetivo.md
    11 - Alcance.md
    12 - Límites y exclusiones.md
    20 - Actores y roles.md
    21 - Historias de usuario/
         HU-001 - ....md
    30 - Requisitos funcionales.md
    31 - Requisitos no funcionales.md
    40 - Restricciones técnicas.md
    50 - Glosario.md
    60 - Riesgos y supuestos.md
    70 - Validación de historias/        ← review pipeline (per HU, once validated)
    71 - Especificaciones técnicas/      ← review pipeline (per HU, once a spec is written)
    72 - Documentación técnica/          ← review pipeline (per HU, once documented)
    73 - Casos borde/                    ← review pipeline (per HU, once edge cases are generated)
    manifest.json
```

The `manifest.json` lists every note with its `id`, `type`, `path`, `title`, and `links` — designed as a clean entry point for downstream tooling. `.telar/` is telar's local state for that vault; nothing in it is meant to be read as an Obsidian note (you may want to add it to your vault's own `.gitignore`, if you keep the vault in git).

---

## Español

Telar convierte documentos de diseño de plataformas (PDFs, DOCX, imágenes) en una nueva carpeta de notas interconectadas mediante `[[wikilinks]]` dentro de un vault de Obsidian existente, junto con un `manifest.json` para uso posterior. También corre cada historia de usuario extraída por un pipeline de revisión local (validar → spec → código → casos borde), escribiendo esos resultados de vuelta en el mismo vault.

Un único binario local en Go, sin necesidad de Python/pip/venv. Cada vault tiene su propia base de datos local (`<vault>/.telar/telar.db`) — no se comparte nada entre vaults, y nada sale de tu máquina.

```bash
go run ./cmd/telar
# → abre http://127.0.0.1:8787 en tu navegador
```

La interfaz está en español y tiene tres páginas — **Ingesta**, **Pipeline**, **Biblioteca** — accesibles por URL con hash (`#/ingest`, `#/pipeline`, `#/story/<id>`, `#/library`), así que recargar o usar atrás/adelante mantiene el lugar.

### Ingesta

En la página **Ingesta**: indica tu carpeta de documentos y tu vault de Obsidian existente, elige un idioma de salida y haz clic en **Run pipeline**.

Apenas eliges la carpeta de entrada, Telar la previsualiza — una tabla de solo lectura con cada documento y la ruta que va a tomar (imagen nativa, PDF nativo, LiteParse, no soportado) antes de escribir nada. Las corridas anteriores aparecen en **Recientes** (las últimas 8, deduplicadas por par entrada+vault); al hacer clic se rellena el formulario. La corrida en sí es asincrónica: el request vuelve enseguida y un tracker muestra cada una de las seis etapas como pendiente / en curso / lista / esperando / error mientras avanza.

**Un paso manual:** la etapa de extracción no llama directamente a la API de Claude. Escribe un paquete de traspaso en `<input>/_preprocesamiento/extract_package/PROMPT.md` y se detiene ahí. La interfaz muestra ese prompt en pantalla con un botón de copiar — incluyendo una instrucción ya armada del tipo "actuá como agente de Claude Code, leé este archivo, guardá el resultado allá" — para que lo corras en otra sesión de Claude Code. Guarda el resultado en `<input>/_preprocesamiento/extraction.json` y haz clic en **Continue pipeline** para terminar; la interfaz detecta sola el archivo de resultado. Es una decisión de diseño deliberada, no una funcionalidad faltante.

### Tablero Pipeline y vaults

La página **Pipeline** es un tablero kanban (Borrador / Validada / Spec lista) con las historias de usuario (HU) del vault seleccionado actualmente. Cada vault tiene su propia base de datos local, así que cambiar de vault cambia todo el tablero. Arriba del tablero hay una barra de filtros (búsqueda por texto, más un selector de plataforma cuando hay más de una) y una vista de lista ordenable.

La primera vez que abrís Pipeline, elegís una carpeta de vault — queda guardada como default y se reabre sola en el próximo arranque. No hace falta correr Ingest de nuevo para cargar historias: si el vault ya tiene carpetas `Plataforma-<nombre>/` (de una corrida anterior, o mantenidas a mano), hacé clic en **Escanear** para leer sus notas HU directamente al tablero. Re-escanear refresca el contenido de cada historia sin pisar su estado de revisión ni los resultados ya guardados, así que editar notas a mano en Obsidian y volver a escanear es un flujo soportado. Correr Ingest sobre un vault también lo escanea automáticamente después, y lo deja como vault activo/default de ahí en adelante.

Al abrir una historia verás cuatro pestañas — **Validar / Spec / Code / Edge cases** — cada una con el mismo patrón de traspaso que la extracción: clic para generar un paquete de prompt, lo corres en otro lado, guardas el resultado, clic de nuevo para que lo recoja. La validación puntúa la historia en 10 dimensiones (0–20); los resultados de spec, code y casos borde se renderizan como markdown formateado, con un toggle para volver al texto crudo. Los resultados completados se escriben de vuelta en el vault junto a las notas originales (`70 - Validación de historias/`, `71 - Especificaciones técnicas/`, `72 - Documentación técnica/`, `73 - Casos borde/`), y quedan registrados en `manifest.json`.

Las historias llevan más que la frase `Como X quiero Y para Z`: un actor, prioridad MoSCoW, estimación t-shirt, dependencias con otras HU, criterios de aceptación Given/When/Then y un bloque de aspectos técnicos. Todo eso es opcional — las extracciones escritas antes de que existieran estos campos siguen funcionando igual.

### Biblioteca de prompts

La página **Biblioteca** muestra los cinco prompts de traspaso que trae Telar (extract, validate, translate, document, edge cases). Cada uno se puede leer, copiar y sobrescribir por vault: guardás tu propio cuerpo y todos los paquetes generados de ahí en adelante lo usan. Las ediciones son append-only, así que las versiones anteriores quedan navegables en **Historial**, y revertir vuelve a la plantilla original. Los puntos de sustitución `%s` se resaltan mientras editás y la cantidad esperada se valida al guardar, así un override no puede romper la generación de paquetes en silencio.

La misma página lista los traspasos de revisión completados recientemente (hasta 100), cada uno enlazando al paquete de prompt del que salió.

### Requisitos

- Go 1.26+
- El binario [`lit`](https://github.com/run-llama/liteparse) (CLI independiente de LiteParse) para extracción de texto local de PDF/DOCX. Si no se indica `--lit-bin`, Telar descarga el binario de la release correspondiente en `~/.cache/telar/bin/lit` en el primer arranque.
- LibreOffice instalado localmente (`lit` lo invoca para convertir DOCX)
- `poppler-utils` (`pdfinfo`, `pdftotext`, `pdfimages`) instalado localmente — usado para detectar PDFs escaneados o con muchas imágenes
- Node.js — **solo** si vas a modificar el frontend (ver [Frontend](#frontend-1)). La UI empaquetada está commiteada, así que compilar y correr Telar no necesita Node.

### Compilación

```bash
go build ./...                # verifica que todo compile
go build -o telar ./cmd/telar # compila un binario para tu sistema/arquitectura actual

go run ./cmd/telar [--port 8787] [--lit-bin /ruta/a/lit] [--vault /ruta/a/vault/de/obsidian] [--no-open]
```

`--vault` abre esa carpeta al arrancar en lugar del default guardado (ver [Tablero Pipeline y vaults](#tablero-pipeline-y-vaults)).

Para compilar binarios de otras plataformas (Linux/macOS, amd64/arm64, además de Windows amd64) en `dist/`:

```bash
make dist
```

No requiere CGO (`modernc.org/sqlite` es Go puro), así que no necesita un toolchain de compilación cruzada. Ojo: `make dist` y `make build` reconstruyen la UI primero, así que esos dos targets sí necesitan Node; `go build ./...` a secas no.

### Frontend

El código fuente de la UI es React + [esbuild](https://esbuild.github.io/) bajo `web/src/`, empaquetado en el `internal/server/web/app.js` commiteado que el binario Go embebe. Las fuentes, el sprite de íconos y `marked` están vendorizados y pinneados — la página servida no carga nada desde un CDN.

```bash
make ui       # npm install + bundle de web/src → internal/server/web/app.js
```

Commiteá el `app.js` regenerado junto con tu cambio de código fuente. Los textos de la interfaz viven todos en un solo lugar (`web/src/strings.js`).

### Ruteo de documentos

| Entrada | Condición | Ruta |
|---|---|---|
| PNG / JPG | — | Bloque de imagen nativo → visión de Claude |
| PDF | Contiene imágenes o está escaneado | Bloque PDF nativo → visión de Claude |
| PDF | Solo texto | LiteParse (local) |
| DOCX | — | LiteParse (local) |

### Resultado

Telar produce una única carpeta nueva **dentro de tu vault de Obsidian existente**. El resto del vault no se modifica.

```
tu-vault-de-obsidian/
  ... (notas existentes sin tocar)
  .telar/                                  ← estado propio de telar, no es una nota del vault
    telar.db                                 (stories/story_outputs/prompt_overrides — ver Tablero Pipeline y vaults)
    review_packages/                         (paquetes de traspaso del pipeline de revisión)
  Plataforma-[nombre]/                     ← nueva carpeta creada aquí
    00 - Índice (MOC).md
    10 - Objetivo.md
    11 - Alcance.md
    12 - Límites y exclusiones.md
    20 - Actores y roles.md
    21 - Historias de usuario/
         HU-001 - ....md
    30 - Requisitos funcionales.md
    31 - Requisitos no funcionales.md
    40 - Restricciones técnicas.md
    50 - Glosario.md
    60 - Riesgos y supuestos.md
    70 - Validación de historias/        ← pipeline de revisión (por HU, al validar)
    71 - Especificaciones técnicas/      ← pipeline de revisión (por HU, al generar spec)
    72 - Documentación técnica/          ← pipeline de revisión (por HU, al documentar)
    73 - Casos borde/                    ← pipeline de revisión (por HU, al generar casos borde)
    manifest.json
```

El `manifest.json` lista cada nota con su `id`, `tipo`, `ruta`, `titulo` y `enlaces` — pensado como punto de entrada limpio para herramientas posteriores. `.telar/` es el estado local de telar para ese vault; nada ahí está pensado para leerse como nota de Obsidian (si versionás el vault con git, puede convenir agregarlo a su `.gitignore`).
