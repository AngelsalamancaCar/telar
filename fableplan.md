# fableplan.md — Telar improvement plan

Full implementation plan for the six improvement phases agreed on 2026-07-05. This document
is the scope contract for that work. Each phase lists its goal, the exact files touched,
new/changed interfaces, step-by-step implementation order, and acceptance criteria. Phases
are designed to land as independent, individually shippable chunks in the order
A → B → C → D → E → F (D can run in parallel with C).

## Status (updated 2026-07-05)

- **Phase A — done.** All four sub-phases (A1–A4) implemented, verified end-to-end with a
  live browser (Playwright) against the real app: zero console errors, zero external
  network requests, fonts/icons/skeletons/cache all render and behave correctly.
- **Phase B — done.** Both hand-off endpoints (B1) and the shared `PromptHandoff` component
  (B2/B3) implemented and verified live: ran the actual ingest extract pause and a real
  review-mode pause end-to-end, including auto-detection picking up a hand-written result
  file within the 3s poll window and resuming automatically.
- **Phase C — done.** Background pipeline run + live status polling (C1), pre-run input
  preview (C2), and a persisted "Recientes" list (C3) all implemented and verified against
  the real running server end-to-end.
- **Phase D — done.** Prompt overrides table + CRUD (D1/D2), five new API endpoints (D3),
  and a working Library page (D4) all implemented and verified against the real running
  server end-to-end.
- **Phase E — done.** Story structure v2 landed atomically: extended schema with
  Gherkin criteria/priority/estimation/dependencies/tecnica (E1), INVEST-based extraction
  prompt rewrite (E2), frontmatter-carrier vault template + round-trip scan parser (E3),
  and the full DB/seed/prompts/parse/API/UI carry-through including the 10-dimension
  validate mode (E4). Verified end-to-end against the real running server: a full
  pipeline run with a v2 extraction.json, v2 vault notes on disk, a validate round-trip
  scoring 17/20 → completeness 85, and a legacy v1 vault re-scan via the H1 fallback.
- **Phase F — done.** Rich output rendering with a vendored markdown renderer (F1), board
  filter bar + platform select + sortable list (F2), and toasts / keyboard shortcuts /
  hash routing / Spanish-chrome `strings.js` / shared empty states (F3). Verified against
  the real running server: served bundle carries the new UI, the markdown sanitizer's
  escaping behavior was exercised directly against the vendored `marked`, and the Phase E
  vault's 10-dimension validate data round-trips into the new panel's inputs.
- **All six phases (A–F) are done.**

### Phase A — what was implemented

- **A1:** `sf/app.jsx` (865 lines) split into `web/src/{main,constants,api,components}.js(x)`
  + `web/src/pages/{ingest,pipeline,story,library}.jsx`. Added `web/package.json`
  (pinned `esbuild`/`react`/`react-dom`, committed `package-lock.json`) and `web/build.mjs`;
  wired into a new `make ui` target that `build`/`dist` now depend on. Deleted the Babel/JSX
  `<script type="text/babel">` runtime path entirely.
- **A2:** React/ReactDOM bundle as the production build. Vendored Space Grotesk + JetBrains
  Mono (variable-font woff2) and a hand-built 4.4KB SVG sprite for the ~15 Tabler icons
  actually used (`web/vendor/icons/tabler-sprite.svg`), replacing the full ~870KB icon
  webfont. `index.html` contains zero `http(s)://` references.
- **A3:** `internal/db/db.go`'s DSN now sets `journal_mode=WAL` + `synchronous=NORMAL`;
  `internal/review/store.go`'s `LatestOutputsByMode` collapsed from 4 sequential queries to
  one windowed query. Added `internal/review/store_test.go` covering multi-version/
  multi-mode retrieval.
- **A4:** `web/src/api.js` provides a cached `useJSON` hook (instant render from cache +
  background revalidation) and `invalidate()` for mutations; Pipeline and Story detail pages
  use it, with the `Cargando…` placeholders replaced by skeleton components.
- Verified: `go build/vet/test/gofmt` clean; ran the real server against a live vault with
  Playwright — zero console errors, zero external network requests, fonts/icons/layout
  render correctly, Ingest → Pipeline → Story navigation all work end to end.

### Phase A — decisions made

- **A1:** `web/package.json` uses regular `npm install` with pinned exact versions
  (`esbuild@0.25.5`, `react`/`react-dom@18.3.1`), not `npx` — a committed `package-lock.json`
  gives reproducible installs, which matters more here than avoiding one small file.
  `web/src/constants.js` was added as an extra module beyond the plan's listed layout
  (`LANGUAGES`/`STAGES`/`REVIEW_MODES`/`STORY_STATUS`/`PIPELINE_STAGES` needed a shared home
  once `app.jsx` split across `pages/*` and `components.jsx`) — a mechanical consequence of
  the split, not a behavior change.
- **A2 (icons):** subsetting was chosen over vendoring the full Tabler webfont (the plan's
  fallback option). The ~15 icon names actually used were fetched as individual outline SVGs
  and combined into one hand-built sprite (`web/vendor/icons/tabler-sprite.svg`, 4.4KB) with
  one `<symbol>` per icon, referenced via `<use href="vendor/icons/tabler-sprite.svg#ti-x">`
  — an external, cacheable reference rather than inlining the sprite into `index.html`, so
  the ~15-icon subset is one file instead of duplicated markup on every page. Stroke/fill are
  set once via CSS on `.ti-icon` (inherited into the referenced content) rather than per-icon,
  matching how the original webfont's color/weight were controlled globally. Adding an icon
  later means re-running the same fetch-and-append step by hand (no build-time subsetting
  tool wired in — not needed at this scale).
- **A2 (fonts):** both Space Grotesk and JetBrains Mono ship as Google's single *variable*
  woff2 file per family (22KB / 31KB) rather than four static per-weight files each — the
  same `@font-face` `font-weight: 400 700` range trick standard tooling uses, discovered by
  inspecting the Google Fonts CSS response (identical file URL repeated across all four
  weight blocks confirmed it was a variable font).
- **A2 (React build):** explicitly set `define: { "process.env.NODE_ENV": '"production"' }`
  in `web/build.mjs` rather than relying on esbuild's default behavior, even though testing
  showed esbuild already picked the production React/ReactDOM build without it — the
  explicit define removes any doubt for future esbuild version upgrades.

### Phase B — what was implemented

- **B1 (backend):** new `internal/server/handoff_handler.go` with two read-only endpoints —
  `GET /api/pipeline/prompt?input_dir=<dir>` (resolves paths via
  `config.NewPipelineConfig`, reads `extract_package/PROMPT.md`, stats `extraction.json`)
  and `GET /api/review/stories/{id}/prompt?mode=<mode>` (resolves via
  `config.StoryPackageDir`/`config.ResultFileName`, requires an active vault). Both return
  `{prompt_path, content, result_path, result_exists}` and never (re)write a package —
  preparation stays with `pipeline.Run`/`extract.Prepare`/`review.Run`. `pipeline.RunResult`
  gained a `ResultPath` field (the ingest card previously had no way to show where the
  extraction result belonged). Exported `review.ValidMode` (was unexported `validMode`) so
  the handler can reject unsupported modes with a 400. Registered both routes in
  `router.go`. Added `internal/server/handoff_handler_test.go` — 7 `httptest`-based cases
  covering missing-input-dir, not-yet-prepared (404), content+result-detection for both
  endpoints, no-vault-selected (400), and invalid-mode (400).
- **B2 (frontend component):** `PromptHandoff` added to `web/src/components.jsx` — renders
  the wrapper prompt (copy button, 2s "Copiado" flip), the full `PROMPT.md` behind a
  `<details>` disclosure (its own copy button), a "Resultado detectado" badge, and a manual
  resume button as fallback. Polls its `promptUrl` every 3s for `result_exists`; stops the
  interval and calls `onResultReady()` the moment it flips true, rather than on every tick.
- **B3 (wiring):** `web/src/pages/ingest.jsx`'s bare-path "Waiting on extraction" card and
  `web/src/pages/story.jsx`'s `ModeCard` waiting branch (previously ~30 lines of duplicated
  copy-button/prompt-display JSX in each) both replaced with `<PromptHandoff>`, each passing
  its own `promptUrl`/`resultPath`/`wrapperPrompt`/`onResultReady`.
- Verified live end-to-end with Playwright against the real running server (not just unit
  tests): drove an actual ingest run with a real PNG fixture through to the extract pause,
  hand-wrote a valid `extraction.json`, and watched the card auto-detect it and resume the
  pipeline to "Vault created" within the 3s poll — zero console errors, zero external
  requests. Repeated for a review mode (`validate`) on the seeded story — generated the
  package, wrote a valid `output.json`, watched auto-detection render the parsed result and
  flip the story to "Validada." Along the way, an intentionally-incomplete hand-fixture
  correctly surfaced the existing validation-error path instead of looping silently,
  confirming that specific acceptance criterion against real (not simulated) behavior.

### Phase B — decisions made

- **`PromptHandoff` internals:** the component takes `resultPath`/`wrapperPrompt` as props
  (computed by the caller, which already has `prompt_path`/`result_path` from the triggering
  POST response) and only uses its `promptUrl` fetch for the full `PROMPT.md` `content` and
  the `result_exists` poll signal — avoids re-deriving paths the caller already has. Polling
  stops permanently after first detection (per the plan's explicit "Polling stops on unmount
  and after detection" — even if the detected result then fails validation, the existing
  error banner surfaces it and the manual resume button remains as fallback, rather than
  re-polling forever).
- **Ingest resume label:** the ingest page's `PromptHandoff` instance overrides
  `resumeLabel` to `"Continue pipeline"` (matching that page's English copy) instead of the
  Spanish default `"Ya guardé el archivo"` used everywhere else — full Spanish-ification of
  the Ingest page's chrome is in scope for Phase F3, not this phase.
- **Error surfacing left in the caller:** `ModeCard`/`IngestPage`'s own `run()` functions
  keep catching and setting their existing local `error` state (never rethrowing) rather
  than having `PromptHandoff` own a second, competing error banner for the same failure —
  the two components would otherwise both render an error for the same validation failure.

### Phase C — what was implemented

- **C1 (backend):** `pipeline.Run` gained a `ProgressFunc` (`func(stage, status string)`)
  parameter — `nil` for existing callers (updated `pipeline_test.go`'s two call sites plus a
  new `TestRunProgressCallback` asserting the exact `running`→terminal-status event sequence
  for both the paused-at-extract call and the resuming call). New
  `internal/server/pipeline_runner.go`: a mutex-guarded `pipelineRunner` singleton — `Start`
  returns `false` without side effects if a run is already active, otherwise resets all six
  stages to `pending` and launches `pipeline.Run` in a goroutine wired to its own `report`
  method as the `ProgressFunc`; `Snapshot` renders the current state for polling. `POST
  /api/pipeline/run` now calls `runner.Start` and returns `202 {started: true}` immediately
  (`409` if a run is already active) instead of blocking on the whole run; new `GET
  /api/pipeline/status` serves `runner.Snapshot()`. Added `pipeline_runner_test.go` (start
  rejects concurrent, snapshot reflects real progress through a hermetic run) and
  `pipeline_handler_test.go` (202-then-poll-to-waiting, 409-while-running).
- **C2 (backend):** `diagnose.Preview(dir)` reuses the existing unexported `sortedFiles`/
  `routeDocument` helpers directly against an arbitrary directory — no `_preprocesamiento`
  writes, no `state.json`, no error on an empty directory (unlike `Run`, which requires a
  non-empty `raw_inputs/`). New `POST /api/diagnose` handler
  (`internal/server/diagnose_handler.go`) validates `input_dir` and returns the same
  `[]diagnose.Entry` shape `diagnostico.json` uses. Added `diagnose_handler_test.go` (missing
  `input_dir`, nonexistent dir, and a read-only-routing assertion that no
  `_preprocesamiento` dir gets created).
- **C3 (backend):** `config.Settings` gained `RecentRuns []RecentRun` plus a
  `WithRecentRun` method (dedupes by `(input_dir, vault_dir)` pair, caps at 8, most-recent
  first — `internal/config/settings_test.go` covers both the cap and the dedupe-replaces-
  in-place behavior). `internal/server/recent_runs.go`'s `recordRecentRun` is called from
  `handlePipelineRun` right after a successful `Start`, best-effort (a settings write
  failure never fails the run itself).
- **C1–C3 (frontend):** `web/src/pages/ingest.jsx` rewritten around the new async contract:
  on mount it fetches `/api/settings` then `/api/pipeline/status` (the latter's fields win
  on overlap, recovering `input_dir`/`vault_dir`/`language` and resuming polling if a run is
  still `running` — covers a page reload mid-run) and starts a 1s poll loop whenever a run
  is active, stopping it the moment `status.running` flips false. `StageTracker`
  (`components.jsx`) was rebuilt around `{stage, status}` pairs instead of a plain
  `{stage, done}` list — a small `sf-spinner` CSS class (new keyframe in `styles.css`) marks
  the `running` stage, badges cover `pending/running/done/waiting/error`, and a live
  elapsed-seconds counter ticks next to the header while `running`. The debounced (400ms)
  `POST /api/diagnose` preview renders a file/route table under the input folder field
  (route badges, `unsupported`-only justification text, a supported/unsupported count line
  near the Run button) as soon as `inputDir` is non-empty. A "Recientes" card lists
  `settings.recent_runs`; clicking one fills all three fields; the list is refetched right
  after a successful run start so it reflects the just-started run without a page reload.
- Verified against the real running server end-to-end via HTTP (see below for why not a
  full browser session): `POST /api/diagnose` on a scratch input dir correctly routed a
  `.png` as `native_image`; `POST /api/pipeline/run` returned `202` immediately and
  `GET /api/pipeline/status` showed `stages` progressing to `extract:waiting` with
  `prompt_path`/`result_path` populated; hand-writing a fixture `extraction.json` and
  re-POSTing resumed through `generate_vault:done` with the real vault folder written to
  disk; `GET /api/settings` showed the run recorded under `recent_runs`; `GET /app.js`
  (the real esbuild-produced bundle) contains the new "Vista previa de documentos",
  "Recientes", and `sf-spinner` strings, confirming the frontend rewrite is actually what's
  being served, not just what's on disk in `web/src`.

### Phase C — decisions made

- **No visual browser verification.** This session's sandbox has no `chromium-cli` and no
  `playwright` installed (checked both). Phase C's UI changes were therefore verified only
  by driving the real server over HTTP end-to-end (the sequence above) plus confirming the
  built `app.js` contains the new UI's strings — not by looking at a rendered page or a
  screenshot. Unlike Phases A/B (verified live with Playwright in an environment where it
  was available), this is a real gap: a rendering bug, layout break, or React error that
  doesn't surface as an HTTP-level failure would not have been caught here. Flagging this
  explicitly rather than claiming full parity with A/B's verification.
- **`diagnose.Preview` reuses `Run`'s private helpers rather than duplicating routing
  logic** — `sortedFiles`/`routeDocument` were already dir-agnostic (they take a path, not a
  `PipelineConfig`), so `Preview` is a ~15-line wrapper instead of a parallel implementation
  that could drift from what an actual run would decide.
- **Recent-runs list lives in `config.Settings`, not a separate file/table** — it's small
  (capped at 8), user-scoped rather than vault-scoped (an input dir can be re-run against
  different vaults), and `Settings` already had exactly this "small persisted UI
  preferences" role.
- **Status snapshot always returns 200, never 404** — even before any run has ever started
  on this server process, `GET /api/pipeline/status` returns all-`pending` stages rather
  than erroring, so the Ingest page's mount-time recovery fetch never needs a special
  "no run yet" branch.
- **`pipelineStatus` duplicates a few fields from the nested `result`** (`waiting_extract`,
  `prompt_path`, `result_path` at the top level, not just inside `result`) — lets the
  frontend read them unconditionally while a run is active (before `result` exists) and
  after it pauses, without a `status.result && status.result.foo` guard everywhere.
- **Drag-and-drop stays cut from scope** (per the plan's original C3 note) — nothing in C1/C2
  changed that reasoning.

### Phase D — what was implemented

- **D1 (schema):** `internal/db/schema.go` gained `prompt_overrides` (idempotent
  `CREATE TABLE IF NOT EXISTS` + a partial unique index enforcing one active row per mode),
  applied automatically on every vault's `.telar/telar.db` open like the rest of the schema.
- **D2 (template plumbing):** new package `internal/promptlib` (shared by `internal/extract`
  and `internal/review`, which don't otherwise import each other, and since "extract" isn't
  one of `review.Mode`'s four values) owns the five-mode `Override` CRUD —
  `Active`/`Set`/`Delete`/`History` — plus `PlaceholderCounts` (3 for the four review modes,
  1 for extract) enforced in `Set` via `strings.Count(body, "%s")`. `internal/review/prompts.go`
  gained `builtinTemplates`, `BuiltinTemplate(mode)`, and `ResolveTemplate(conn, mode)`;
  `BuildPrompt` now takes the resolved template string as a parameter instead of switching on
  a package-level const internally, and `review.go`'s `prepare()` calls `ResolveTemplate` right
  before `BuildPrompt` (both already had `conn` in scope). `internal/extract/extract.go`'s
  `Run`/`Prepare` gained a `conn *sql.DB` parameter (the pipeline's vault connection, already
  threaded through `pipeline.Run` for seeding) to resolve an active `promptlib.ModeExtract`
  override the same way, plus an exported `BuiltinTemplate()` accessor.
- **D3 (API):** new `internal/server/library_handler.go` — `GET /api/library/prompts` (all
  five modes' builtin body + active override + placeholder count), `PUT
  /api/library/prompts/{mode}` (validates and saves, 400 on bad mode or wrong placeholder
  count), `DELETE /api/library/prompts/{mode}` (revert to builtin), `GET
  /api/library/prompts/{mode}/history` (past deactivated overrides), and `GET
  /api/library/handoffs` (new `internal/review/handoffs.go`'s `ListHandoffHistory`, joining
  `audit_log`'s existing "completed" rows against `stories` and resolving each row's
  deterministic package path via the existing `config.StoryPackageDir`, capped at 100, newest
  first). All five routes registered in `router.go`.
- **D4 (frontend):** `web/src/pages/library.jsx` rewritten from its Phase-A stub into two
  tabs. "Prompts": one card per mode (builtin vs "Personalizado" badge, body with `%s`
  highlighted via a small `<mark>` wrapper, copy button, an inline textarea editor with
  live placeholder-count feedback gating the Save button, save/revert-to-builtin, and an
  on-demand history list). "Historial de hand-offs": a table from the D3 endpoint with
  "Abrir historia" (reuses the existing `onOpenStory` navigation callback already threaded
  through `main.jsx`) and "Copiar prompt" (fetches content via the existing B1
  `GET /api/review/stories/{id}/prompt` endpoint, no new fetch path needed). The Library nav
  button (previously permanently `disabled`) now navigates to the page. `web/src/api.js`
  gained `putJSON`/`deleteJSON` alongside the existing `postJSON`, all three now sharing one
  `sendJSON(method, url, body)` helper.
- Verified against the real running server end-to-end over HTTP (same rationale as Phase C —
  no Playwright/chromium-cli in this sandbox): switched to a scratch vault, confirmed
  `GET /api/library/prompts` returned all 5 modes as builtin; saved a 3-placeholder override
  on `validate` and confirmed it appeared as the active override on re-list; confirmed a
  wrong-placeholder-count save was rejected with a 400; deleted it and confirmed `GET
  .../history` then showed exactly the deactivated row; seeded a real HU-001 story via
  `POST /api/vault/scan`, saved a distinctively-marked override on `edge_cases`, ran that
  mode, and confirmed the marker text appeared verbatim in the real `PROMPT.md` served back
  through the existing B1 endpoint — proving the override actually reaches a live-generated
  hand-off package, not just the DB row; wrote a fixture `output.json`, resumed the mode to
  completion, and confirmed `GET /api/library/handoffs` returned the completed
  (story, mode, timestamp, package path) entry. `go build/vet/test/gofmt` clean throughout;
  `make ui` bundle confirmed to contain the new "Historial de hand-offs" / "Revertir a
  builtin" strings, so the served `app.js` matches what's on disk in `web/src`.

### Phase D — decisions made

- **Override CRUD lives in a new `internal/promptlib` package, not inside `internal/review`.**
  "extract" needs the same override mechanism but isn't a `review.Mode` value, and
  `internal/extract` importing `internal/review` (or vice versa) for five lines of CRUD would
  be a strange dependency for what's otherwise two independent hand-off preparers. A third
  package shared by both, matching how `internal/db/schema.go` already owns the DDL both
  depend on, was more honest about the actual shape of the dependency.
  - **How to apply:** [[phase-d-prompt-library]] if E's story-structure work or F's polish
    ever needs a sixth overridable template, it belongs in `promptlib.Modes` alongside a
    `PlaceholderCounts` entry, not bolted onto `review` or `extract`.
- **`BuildPrompt` takes the resolved template as a parameter instead of resolving it
  internally** — matches the plan's stated preference ("resolution happens in
  `review.prepare`") and keeps `BuildPrompt` a pure string-assembly function with no DB
  dependency, which is what let `prompts_test.go`'s existing table-driven tests keep working
  with only a one-argument signature change (each call site now passes the matching builtin
  const explicitly) rather than needing a DB fixture per test.
- **`ListHandoffHistory` reuses `audit_log`'s existing "completed" rows** rather than adding
  a new "prepared" audit event — `persistResult` already writes exactly one audit row per
  completed mode run, which is precisely the "past hand-off" the Library page's history tab
  needs to show; no new write path, no schema change beyond D1's `prompt_overrides` table.
- **Extract's override wiring reuses `pipeline.Run`'s existing `conn` parameter** rather than
  the plan's suggested fallback ("ship extract-override support last... if wiring conn
  through proves invasive") — `conn` was already threaded into `extract.Run`'s one call site
  for `review.SeedStories`, so adding one more parameter to `Run`/`Prepare` was mechanical,
  not invasive; all three of D2's template overrides shipped together in this phase.

### Phase E — what was implemented

- **E1 (schema):** `internal/schema` gained `CriterioAceptacion` (Dado/Cuando/Entonces,
  with a custom `UnmarshalJSON` accepting legacy plain strings into `Entonces`, plus a
  `Line()` renderer producing the "Dado X, cuando Y, entonces Z" prose form every DB/prompt
  consumer uses), `AspectosTecnicos` (with an `Empty()` helper the vault template uses to
  omit the section), and the new `HistoriaUsuario` fields (`actor_id`, `prioridad`,
  `estimacion`, `dependencias`, `tecnica`). `Validate()` enforces the MoSCoW/t-shirt enums
  (empty allowed), `HU-\d{3}` dependency format, dangling-dependency/-actor references as
  errors, and self-dependency rejection. `JSONSchema`'s `historias_usuario` items carry
  `description` strings on every new property instructing the extraction agent;
  `required` stays `[id, rol, necesidad, beneficio]`. New tests: legacy string criteria,
  enum rejection, dangling references, `Line()` formatting.
- **E2 (extraction prompt):** `systemPromptTemplate` rewritten in Spanish with five rule
  blocks — INVEST as generation rules (including the four split heuristics), Gherkin
  criteria rules (≥1 happy path + ≥1 negative, no ambiguous adjectives, measurable
  thresholds), persona/actor_id rules, MoSCoW/t-shirt rules with explicit
  leave-empty-rather-than-invent instruction, and technical-extraction rules
  (docs-only, never invent a stack). Single `%s` (language) contract unchanged, so
  Phase D's promptlib placeholder count (1) and existing overrides are unaffected.
- **E3 (vault template + parser):** `historia_usuario.tmpl` v2 renders frontmatter as the
  machine-readable carrier (actor/rol/necesidad/beneficio/prioridad/estimacion/
  dependencias; prose values quoted via a new `yamlEscape` template func, plus a `join`
  func), Gherkin bullets (`- **Dado** … **Cuando** … **Entonces** …`, plain bullet when
  only `Entonces` set), an `## Aspectos técnicos` section (omitted when `tecnica` is
  empty), and `- Depende de:` wikilinks resolved to real note basenames via a new
  `huContext{HistoriaUsuario, DepLinks}` (ids alone don't match note filenames).
  `scan.go` parses frontmatter first (hand-rolled `key: value` / `key: "quoted"` /
  `key: [a, b]` scanner — no YAML dependency; exotic hand-edited YAML documented as
  unsupported), falls back to the H1 regex for legacy notes, recognizes both Gherkin and
  plain criteria bullets (normalizing Gherkin through `CriterioAceptacion.Line()` so
  scanned and seeded criteria text match), and round-trips the `## Aspectos técnicos`
  section back into structured JSON. New tests: full render→scan round-trip against the
  real templates, frontmatter escape handling, v2 rendering assertions in `vault_test.go`;
  the existing v1-fixture scan tests continue passing untouched (legacy regression).
- **E4 (carry-through):** `stories` gained `priority`/`estimate`/`dependencies`/`technical`
  columns — present in `schemaDDL` for fresh DBs and added to pre-Phase-E DBs via a new
  `ensureColumn` (PRAGMA table_info) helper in `internal/db/schema.go`. `seed.go` and
  `scan.go` populate them (criteria stored as `Line()` prose in the existing `criteria`
  column, so review prompts and UI needed no migration); `store.go`'s `Story` struct/
  columns/scanner extended. `storyJSON` embeds priority/estimate/dependencies/technical
  (as raw JSON, only when set) so all four modes see them. `validate` builtin now scores
  10 dimensions (added `criteria_testability`, `technical_readiness`; total 0–20) with
  a one-line definition of each new dimension; `translate` instructs that `technical`
  fields are binding constraints; `edge_cases` instructs that declared dependencies/
  integrations are prime edge-case sources. `parse.go` gained
  `ValidateOutput.MaxScore()` (2 × dimensions present, legacy fallback 16) used both for
  range validation and by `scoreToCompleteness(total, max)` — legacy 8-dimension outputs
  keep displaying correctly. API: `storyListItem` gained `goal`/`priority`; `storyDetail`
  gained `priority`/`estimate`/`dependencies` (decoded array)/`technical` (raw JSON).
  UI: story detail shows priority/estimate badges, clickable dependency chips
  (`platform + "_" + dep` navigation via a new `onOpenStory` prop), and an "Aspectos
  técnicos" card; board cards show a priority badge + 2-line goal snippet
  (F2's data plumbing, landed here per plan).
- Verified end-to-end against the real running server over HTTP (same rationale as C/D —
  no Playwright in this sandbox): full pipeline run on a PNG fixture paused at extract
  with a PROMPT.md containing the INVEST/Gherkin/MoSCoW rules and the extended JSON
  schema; hand-wrote a v2 extraction.json (object criteria, prioridad/estimacion,
  HU-002→HU-001 dependency, tecnica block); resume produced v2 vault notes (frontmatter
  carrier + `Depende de` wikilink verified on disk) and seeded stories whose list/detail
  API responses carried all new fields; validate mode's generated PROMPT.md contained the
  10 dimensions and the story's technical JSON, and a hand-written 17/20 result
  round-tripped to `completeness: 85`; a hand-built legacy v1 vault scanned correctly via
  the H1 fallback (persona/goal/value populated, priority empty). `go build/vet/test`,
  `gofmt -l`, and `make ui` all clean.

### Phase E — decisions made

- **`CriterioAceptacion.Line()` lives in `internal/schema`, not `internal/review`** — both
  `seed.go` (extraction → DB) and `scan.go` (note → DB) must produce byte-identical
  criteria prose or re-scans would "change" criteria without any edit; putting the one
  formatter next to the type is what guarantees that.
- **Dependency wikilinks resolve to note basenames at render time** (`huContext.DepLinks`,
  computed in `vault.Run` from the full extraction) rather than linking `[[HU-002]]` —
  Obsidian links target filenames, and HU note filenames embed the rol slug
  (`HU-002 - gerente.md`), so id-only links would dangle. Frontmatter `dependencias`
  stays id-only (machine-readable carrier; scan.go reads that, not the wikilinks).
- **Self-dependency added as a validation error** beyond the plan's dangling-reference
  rule — `HU-001` depending on itself passes both the pattern and existence checks but is
  always an extraction mistake; cheap to reject at the same place.
- **`MaxScore()` derives from dimensions present, with a legacy fallback of 16 when
  `dimension_scores` is empty** — the plan's "read total dimensions from the parsed
  result" rule, extended to cover outputs that omit dimensions entirely (old stored rows,
  minimal hand-written results): those predate Phase E, so the pre-E max (16) is the only
  correct assumption. A side effect is stricter validation: a result whose `total_score`
  exceeds 2×(dimensions present) is now rejected instead of accepted (parse_test's old
  1-dimension/score-12 fixture was exactly that inconsistency and was updated).
- **New DB columns appear in both `schemaDDL` and `ensureColumn`** — fresh vault DBs get
  them straight from `CREATE TABLE`, pre-Phase-E DBs get `ALTER TABLE`d on open;
  `ensureColumn` no-ops when the column exists, so both paths stay idempotent.
- **`storyJSON` includes the new fields only when non-empty/non-default** — legacy
  stories' review prompts stay byte-identical to pre-Phase-E output (no noise keys like
  `"dependencies": []`), which also keeps the existing `prompts_test.go` expectations
  meaningful.
- **`estado: extraido` frontmatter stays static** — the DB `status` column is the review
  pipeline's source of truth; mirroring it into note frontmatter would create a second
  writer for the `00`–`60`-style "never rewritten after generation" sections, which
  Phase 3 deliberately avoided.

### Phase F — what was implemented

- **F1 (rich output rendering):** `marked@15.0.12` added as the one new (pinned, bundled)
  dependency; `Markdown` in `components.jsx` renders it with two renderer overrides — raw
  HTML tokens (block and inline) are entity-escaped and rendered as text, and link hrefs
  that aren't http(s)/anchor/relative are dropped to plain text — since output files are
  hand-supplied by external agents. A `.sf-md` style block themes headings/tables/code/
  blockquotes to match the design system. `story.jsx` gained per-mode output views behind
  a shared formatted↔raw `ViewToggle`: `MarkdownOutput` (translate/document, "Ver
  original" toggle), `ValidateOutputView` (score dial reusing `ScoreBar` against the
  output's own max = 2×dimensions present, per-dimension grid with 0–2 dots + comments,
  readiness badge, blocking-issue red rows, recommended-addition rows, rewritten-goal
  callout), and `EdgeCasesOutputView` (risk-colored badge table with test-type chips).
  Raw JSON stays one toggle away in all three.
- **F2 (board/list usability):** filter bar above the board — free-text search matching
  hu_id/persona/goal plus a platform `<select>` populated from the distinct platforms in
  the response, only rendered when >1 platform. Cards show the platform (mono, dim) in
  that same >1 case. Column headers show `count · avg-completeness`. The list view's
  Estado/Completitud columns sort on click (toggle asc/desc with an arrow indicator) and
  the list shows a Plataforma column when >1. The stats row computes over the *filtered*
  set so search + stats agree.
- **F3 (interaction polish):** `ToastProvider`/`useToasts` in `components.jsx` (fixed
  bottom-center `.sf-toasts` stack, 3.2s auto-dismiss, confirmations only — errors stay
  inline); wired for prompt copied, result detected, override saved/reverted, vault scan
  finished, and pipeline started; `VaultBar`'s inline flash note replaced. Keyboard: `Esc`
  navigates story detail → board and `/` focuses the board search, both skipped while a
  form control has focus. Hash routing: hand-rolled `parseHash`/`navigate` in `main.jsx`
  (`#/ingest`, `#/pipeline`, `#/story/<id>`, `#/library`) so reload and back/forward
  preserve location. Language pass: new `web/src/strings.js` holds the UI chrome in
  Spanish (nav, page titles, buttons, table headers, toasts, stage labels — Ingest page
  fully de-anglicized, `STAGES`/`STORY_STATUS` labels moved/translated); technical
  identifiers (mode ids, HU-XXX, paths) untouched. `EmptyState` extracted from
  VaultPicker's pattern and reused for the board's no-stories/no-filter-match states and
  the Library's no-vault/no-handoffs states.
- Verified against the real running server over HTTP (same rationale as C–E): served
  `app.js` and `styles.css` contain the new router/toast/markdown artifacts and Spanish
  chrome; the vendored `marked` + escaping config was exercised directly under node
  (script blocks and inline HTML render as escaped text, code blocks keep proper
  single-escaping, `javascript:` links degrade to plain text, tables/headings render);
  the Phase E vault's story detail API still serves the 10-dimension validate JSON,
  priority and goal fields the new views consume. `go build/vet/test`, `gofmt -l`, and
  `make ui` all clean.

### Phase F — decisions made

- **`marked` over `micromark`:** marked ships a single ESM file with a renderer-override
  API, which is exactly the hook the sanitization strategy needs (escape `html` tokens,
  filter `link` hrefs); micromark's extension model is heavier for the same job. Version
  pinned exact (`15.0.12`) like every other dependency.
- **Sanitize-by-escaping at the token level, not a post-parse DOM sweep** — overriding
  marked's `html` renderer turns *every* raw-HTML path (block and inline) into text in
  one place, with no allowlist to maintain and no second parsing pass; code blocks keep
  marked's own correct single-escaping because they never hit the `html` token path.
  Returning `false` from the `link` override falls back to marked's default anchor
  rendering, so only non-http(s)/anchor/relative hrefs lose their link-ness.
- **Stats row computes over the filtered set** — with a filter active, "Historias: 3"
  next to a board showing 3 cards is coherent; global totals under a filter would look
  like a bug. Clearing the filter restores the global numbers.
- **Esc/`/` listeners live in the pages that own them, not a global keymap** — story.jsx
  binds Esc, pipeline.jsx binds `/`; both check the event target isn't a form control.
  Two listeners don't justify a keymap abstraction, and page-scoped binding means the
  shortcuts exactly track which page is mounted.
- **Toasts are confirmations only** — per the plan's "errors stay inline where they are
  actionable", every existing inline error banner stays; `useToasts` returns a no-op
  outside the provider so components render standalone.
- **`strings.js` scope:** all UI *chrome* moved/translated (nav, titles, buttons, labels,
  toasts, empty states); mode display labels ("Validar", "Spec", "Code", "Edge cases")
  stay in `constants.js` since they're identifier-adjacent product terms, and inline
  Spanish error messages thrown from fetch helpers stay put — they were already in the
  product language and moving them buys nothing until a real second locale exists.
- **Hash router state lives in one `route` object** — `navigate` writes `location.hash`
  and lets the `hashchange` listener update state (single source of truth), with a
  direct `setRoute` only for the no-op-hash case; story ids are URI-encoded into the
  hash and decoded on parse.

Baseline observations that motivated the plan:

- `internal/server/web/index.html` loads React **development** UMD builds, Babel
  standalone, Google Fonts, and Tabler icons from three CDNs, then compiles the whole
  865-line `sf/app.jsx` in the browser on every load. First render costs seconds and the
  app is unusable offline — despite telar being a single local binary.
- `internal/db.Open` sets `foreign_keys` + `busy_timeout` but not `journal_mode=WAL` or
  `synchronous=NORMAL`; `LatestOutputsByMode` issues 4 sequential queries per story.
- The ingest extract hand-off card (`app.jsx` "Waiting on extraction") shows only a bare
  file path — no prompt preview, no copy button — while the review `ModeCard` already has
  a working "Copiar prompt" button. Inconsistent hand-off UX.
- `POST /api/pipeline/run` is fully synchronous; the stage tracker only updates after the
  whole run returns. No live progress, no per-document diagnosis preview.
- The "Library" nav button is permanently `disabled`.
- The extraction prompt (`internal/extract/extract.go`) has no user-story craft guidance
  (no INVEST, no Gherkin, no priority/dependency rules), and `schema.HistoriaUsuario`
  carries zero technical fields.
- `internal/review/scan.go` round-trips stories by regex-matching the H1 heading of each
  HU note — fragile against any template change.

---

## Phase A — Frontend build pipeline + load-time foundation ✅ DONE

**Goal:** first paint in well under a second, fully offline operation, and a module layout
that phases B–F can build on. Also the two cheap DB wins.

### A1. esbuild bundling of the UI

New directory layout (source moves out of the embedded tree; only built output is embedded):

```
web/                          # NEW: frontend source, not embedded
  src/
    main.jsx                  # entry: App shell + router state (from app.jsx)
    pages/ingest.jsx
    pages/pipeline.jsx        # kanban/list board
    pages/story.jsx           # story detail + ModeCard
    pages/library.jsx         # Phase D (stub until then)
    components.jsx            # Icon, Seg, ScoreBar, ModeDots, FolderField, PromptHandoff (B)
    api.js                    # fetch helpers + cache (A4)
  vendor/                     # checked-in, pinned copies (see A2)
internal/server/web/          # embedded output only
  index.html                  # rewritten: local assets, <script src="app.js">
  app.js                      # esbuild output (generated, committed — see note)
  styles.css                  # unchanged location
  vendor/...                  # copied at build time
```

- Add `web/build.mjs` (or plain `esbuild` CLI invocation in the Makefile):
  `esbuild web/src/main.jsx --bundle --minify --jsx=automatic --outfile=internal/server/web/app.js`.
- Makefile: new `ui` target running the esbuild step; `build` and `dist` depend on it.
  esbuild is fetched via `npx esbuild@<pinned>` (no package.json needed) or a committed
  `package.json` with esbuild as the single devDependency — decide at implementation time,
  but pin the version either way.
- **Committed output policy:** commit `internal/server/web/app.js` so `go build ./...`
  keeps working with zero Node toolchain (CI, `go install`). The `ui` Make target
  regenerates it; a `go:generate` line in `internal/server/assets.go` documents the
  command.
- Split `app.jsx` mechanically into the modules above — no behavior changes in this phase
  beyond what A2–A4 specify. Delete `internal/server/web/sf/app.jsx` and the Babel/JSX
  `<script type="text/babel">` path.

### A2. Vendor all runtime assets (offline single binary)

- React + ReactDOM 18 **production** builds bundled *into* `app.js` by esbuild (import from
  npm copies in `web/vendor/`, or keep the UMD globals pattern and vendor the two
  `.production.min.js` files — prefer real imports since we now have a bundler).
- Fonts: download Space Grotesk (400/500/600/700) and JetBrains Mono (400/500/700) as
  woff2 into `internal/server/web/vendor/fonts/`, add `@font-face` rules at the top of
  `styles.css`, delete the Google Fonts `<link>`s.
- Icons: replace the full Tabler webfont CDN link with a subset. Telar uses ~20 icon names
  (`file-upload`, `layout-kanban`, `books`, `folder`, `folder-open`, `pin`, `pinned`,
  `player-play`, `alert-triangle`, `check`, `copy`, `refresh`, `list`, `arrow-left`,
  `notebook`, plus any added in B–F). Vendor the Tabler SVG sprite for just these and
  change `Icon` to render `<svg><use href="#ti-..."></use></svg>`, or vendor the full
  webfont locally if subsetting proves fiddly. Either way: zero CDN requests.
- Acceptance: `index.html` contains no `http(s)://` URLs; app fully works with networking
  disabled; Lighthouse/manual first-paint noticeably instant.

### A3. SQLite pragmas + query collapse

- `internal/db/db.go`: extend the DSN to
  `_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)`.
  Keep `SetMaxOpenConns(1)`. Note in the doc comment that WAL adds `-wal`/`-shm` files
  next to `telar.db` inside `<vault>/.telar/`.
- `internal/review/store.go`: replace `LatestOutputsByMode`'s 4-query loop with one query:

  ```sql
  SELECT mode, version, output_json, output_text, created_at FROM (
    SELECT *, ROW_NUMBER() OVER (PARTITION BY mode ORDER BY version DESC) rn
    FROM story_outputs WHERE story_id = ?
  ) WHERE rn = 1;
  ```

  `LatestOutput` (single mode) stays as-is for `review.Run`/`gatherInputs`.
- Update `internal/db/schema_test.go` / add a store test covering the new query against a
  story with multiple versions across modes.

### A4. Frontend data layer: cache + skeletons

- `web/src/api.js`: `getJSON(url, {revalidate})` with an in-memory `Map` cache. Page
  mounts render cached data immediately and revalidate in the background; mutations
  (`POST /api/vault*`, mode runs, pipeline run) invalidate the affected keys.
- Story list survives Ingest ↔ Pipeline ↔ Story navigation without refetch flicker.
- Replace both `Cargando…` placeholders with skeleton components (shimmering card/table
  rows via a small CSS class in `styles.css`) shown only on cold cache.

**Phase A acceptance:** `go build ./...`, `go vet ./...`, `go test ./...`, `gofmt -l .`
clean; `make ui && make build` produces a binary whose UI loads instantly offline; all
existing flows (ingest run, extract hand-off, vault pick/scan, board, story detail, four
review modes) still work end-to-end.

---

## Phase B — Universal "Copy prompt" hand-off component ✅ DONE

**Goal:** every moment the user must carry a prompt to an external agent shows the same
card: full prompt preview, one-click **Copiar prompt**, result path, and automatic
detection of the saved result.

### B1. Backend: serve prompt content and result readiness

New handler file `internal/server/handoff_handler.go`:

- `GET /api/pipeline/prompt?input_dir=<dir>` → `{prompt_path, content, result_path,
  result_exists}`. Reads `<input_dir>/_preprocesamiento/extract_package/PROMPT.md` (path
  helpers already in `internal/config.PipelineConfig`) and stats
  `_preprocesamiento/extraction.json`. 404 if no package has been prepared yet.
- `GET /api/review/stories/{id}/prompt?mode=<mode>` → same shape. Resolves the package
  dir via `config.StoryPackageDir(dbPath, storyID, huID, mode)` + `config.ResultFileName`
  (all existing helpers); requires the active vault (`requireVault`).
- Both endpoints are read-only and never *create* a package — preparation stays with
  `pipeline.Run` / `review.Run` exactly as today.
- Router: register both in `internal/server/router.go`.

Also change `RunResult` (`internal/pipeline/pipeline.go`) to include `result_path`
(`_preprocesamiento/extraction.json` absolute path) next to the existing `prompt_path`,
so the ingest card can show where the file must land without string-building in JS.

### B2. Frontend: `PromptHandoff` component

New component in `web/src/components.jsx`, replacing both existing waiting cards:

```
PromptHandoff({
  title,            // "Esperando extracción" / "Esperando resultado"
  promptUrl,        // endpoint from B1 to fetch {content, result_exists, ...}
  resultPath,
  wrapperPrompt,    // buildAgentPrompt(...) output — the copy payload
  onResultReady,    // called when result_exists flips true (or manual click)
})
```

Behavior:

- Fetches prompt content on mount; shows the **wrapper prompt** (the short "act as agent,
  read X, save to Y" text — what the user actually pastes) in a code block, with the full
  PROMPT.md content behind a collapsible `<details>`-style "Ver PROMPT.md completo"
  section (both copyable, each with its own copy button).
- **Copiar prompt** button: existing `copyToClipboard` helper moves into
  `components.jsx`; button flips to check-icon "Copiado" for 2 s (behavior identical to
  today's ModeCard button, now shared).
- **Auto-detect result:** while mounted, polls the B1 endpoint every 3 s for
  `result_exists`. When true, shows "Resultado detectado" and calls `onResultReady`
  automatically. The manual button ("Ya guardé el archivo" / "Continue pipeline") remains
  as fallback and for immediate re-check. Polling stops on unmount and after detection.
- Keep `buildAgentPrompt` (Spanish wrapper) as the copy payload for both flows; the
  ingest flow gains it (today it has nothing to copy). For ingest, the wrapper's step 3
  points at the absolute `result_path` from B1.

### B3. Wire-in

- `pages/ingest.jsx`: replace the `waiting_extract` card. `onResultReady` re-invokes
  `POST /api/pipeline/run` (same body) — the pipeline's resume semantics make this the
  "continue" call.
- `pages/story.jsx` `ModeCard`: replace the waiting branch. `onResultReady` re-invokes
  `POST /api/review/stories/{id}/run` with the same mode.

**Phase B acceptance:** both hand-off points show identical cards with working copy
buttons; saving a valid result file externally advances the flow within ~3 s without any
click; invalid result files still surface the existing validation error (from the run
endpoints) rather than looping silently.

---

## Phase C — Ingest / data-loading experience ✅ DONE

**Goal:** the pipeline run stops being a blocking black box; the user sees what will be
ingested before running and watches stages progress live.

### C1. Background pipeline run + status endpoint

- New `internal/server/pipeline_runner.go`: a small in-process run manager
  (`sync.Mutex`-guarded singleton — one run at a time, matching today's reality) holding
  `{running bool, input_dir, vault_dir, language, started_at, stages []StageStatus,
  result *pipeline.RunResult, err string}`.
- `internal/pipeline`: add a progress callback. `Run(...)` gains an optional
  `func(stage string, status string)` (values: `running`, `done`, `waiting`, `error`)
  invoked at each stage boundary; `nil` keeps current behavior. This is a signature
  change — update `pipeline_test.go` call sites.
- `POST /api/pipeline/run` becomes: 409 if a run is already active; otherwise starts the
  goroutine and returns `202 {started: true}` immediately.
- `GET /api/pipeline/status` → the manager snapshot: per-stage status list (all six
  stages, `pending/running/done/waiting/error`), `waiting_extract` + prompt/result paths
  when paused, final `RunResult` when finished, error text on failure. Poll-friendly;
  SSE explicitly deferred (polling every 1 s during an active run is fine locally).
- `pages/ingest.jsx`: `run()` starts the run then polls status; `StageTracker` gets a
  third state (spinner for `running`, red badge for `error`) and elapsed time; on
  `waiting` it renders the Phase B `PromptHandoff`; on done, the existing success card.
  Page reload mid-run recovers state from `GET /api/pipeline/status` on mount.

### C2. Pre-run input preview (standalone diagnose)

- `POST /api/diagnose` `{input_dir}` → `[{file, route, reason}]`. Implementation reuses
  `internal/diagnose` against the raw input dir directly (read-only — no
  `_preprocesamiento` writes, no state.json). If `diagnose.Run` currently assumes the
  ingest snapshot layout, add a thin `diagnose.Preview(dir)` wrapper in that package.
- Ingest page: when `inputDir` is set (picker or typing, debounced), fetch the preview
  and render a file table: name, detected route badge (`native_pdf` / `native_image` /
  `liteparse` / `unsupported`), and a warning row-style for `unsupported` — the user sees
  "this file will be skipped" *before* running. Run button shows counts
  ("5 documentos, 1 no soportado").

### C3. Recent runs

- `internal/config/settings.go`: add `RecentRuns []RecentRun` (`{input_dir, vault_dir,
  language, last_run_at}`, capped at 8, most-recent-first, deduped by input+vault pair)
  to the persisted settings JSON; update on every successful run start.
- Ingest page: "Recientes" list under the form; clicking one fills all three fields.
- Drag-and-drop (from the original sketch) is **cut from scope**: browsers don't expose
  real filesystem paths for dropped folders, and telar's pipeline works on directories.
  The picker + recents + preview cover the actual friction.

**Phase C acceptance:** starting a run returns immediately; stage tracker animates
through stages; killing/reloading the tab mid-run and reopening shows correct live state;
unsupported files are flagged before running; a paused run shows the B hand-off card and
auto-resumes when `extraction.json` appears.

---

## Phase D — Library page: a real prompt library ✅ DONE

**Goal:** the Library nav becomes a working page where every prompt telar uses is
browsable/copyable, and users can override the review prompts without recompiling.

### D1. Data model

Add to `internal/db/schema.go` DDL (idempotent `CREATE TABLE IF NOT EXISTS`, per-vault DB
— overrides travel with the vault, which is correct since prompts relate to that vault's
domain):

```sql
CREATE TABLE IF NOT EXISTS prompt_overrides (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  mode       TEXT NOT NULL CHECK (mode IN ('extract','validate','translate','document','edge_cases')),
  name       TEXT NOT NULL DEFAULT '',
  body       TEXT NOT NULL,
  active     INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_prompt_overrides_active
  ON prompt_overrides(mode) WHERE active = 1;
```

One active override per mode; history rows keep `active=0` (edit = deactivate old +
insert new, giving free versioning).

### D2. Template plumbing

- `internal/review/prompts.go`: extract the four `const ...Template` strings into a
  `builtinTemplates map[Mode]string`; add
  `ResolveTemplate(conn *sql.DB, mode Mode) (body string, custom bool, err error)` that
  returns the active override if present, else the builtin. `BuildPrompt` gains the
  resolved template as input (or takes `conn` — pick the variant that keeps
  `prompts_test.go` simplest; preference: pass the template string in, resolution happens
  in `review.prepare`).
- Override bodies use the same `%s` placeholder contract as the builtins (language,
  result path, input JSON — in that order). Document the contract in the Library UI and
  validate on save: body must contain exactly the expected number of `%s` verbs
  (`strings.Count(body, "%s")`), reject otherwise with a clear error.
- `internal/extract/extract.go`: same treatment for `systemPromptTemplate` — but note the
  extract stage runs against the *pipeline's* vault DB connection (available in
  `pipeline.Run` since seeding already needs it), so `extract.Prepare` gains an optional
  template parameter that `pipeline.Run` resolves. If wiring `conn` through to extract
  proves invasive, ship extract-override support last within this phase.

### D3. API

New `internal/server/library_handler.go`:

- `GET /api/library/prompts` → for all five modes: `{mode, builtin_body, override:
  {id, name, body, updated_at} | null, placeholders: [...]}`.
- `PUT /api/library/prompts/{mode}` `{name, body}` → validate placeholder count,
  deactivate current, insert new active. Returns the saved row.
- `DELETE /api/library/prompts/{mode}` → deactivate override (revert to builtin).
- `GET /api/library/prompts/{mode}/history` → past override rows.
- `GET /api/library/handoffs` → recent hand-off packages from `audit_log` joined with
  stories (mode, story, timestamp) plus the deterministic package path, so any past
  prompt can be reopened/copied via the B1 endpoints.

### D4. UI (`web/src/pages/library.jsx`)

- Enable the nav button. Two tabs:
  - **Prompts:** one card per mode. Shows builtin vs "Personalizado" badge, prompt body
    with `%s` placeholders visually highlighted (wrap in a styled span during render),
    copy button (reusing the shared copy helper), **Editar** (textarea editor with
    placeholder-count validation feedback + save/revert-to-builtin), and history list.
  - **Historial de hand-offs:** table from `GET /api/library/handoffs`; each row links to
    the story detail and offers "Copiar prompt" (fetching content via the B1 endpoint).
- Editing warns that changes apply to newly generated packages only (existing PROMPT.md
  files on disk are not rewritten until the next `prepare`).

**Phase D acceptance:** overriding the validate prompt changes the PROMPT.md generated by
the next validate run in that vault; deleting the override reverts; placeholder-count
mismatch is rejected at save; all five builtin prompts are browsable/copyable; hand-off
history lists past packages.

---

## Phase E — Story structure v2 + best-practice prompts ✅ DONE

**Goal:** stories carry priority, dependencies, Gherkin criteria, and technical
implementation fields end-to-end (extraction → schema → vault note → DB → review
prompts), and every prompt teaches the agent real user-story craft (INVEST, splitting,
testable criteria). This phase is atomic: schema, templates, parser, seed, and prompts
must land together.

### E1. `internal/schema` — extend `HistoriaUsuario`

```go
type CriterioAceptacion struct {
    Dado     string `json:"dado"`      // Given
    Cuando   string `json:"cuando"`    // When
    Entonces string `json:"entonces"`  // Then
}

type AspectosTecnicos struct {
    NotasTecnicas        string   `json:"notas_tecnicas"`
    ComponentesAfectados []string `json:"componentes_afectados"`
    EntidadesDatos       []string `json:"entidades_datos"`
    DependenciasTecnicas []string `json:"dependencias_tecnicas"` // libs, services, integrations
}

type HistoriaUsuario struct {
    ID                     string               `json:"id"`
    ActorID                string               `json:"actor_id"`  // must match an Actores id
    Rol                    string               `json:"rol"`
    Necesidad              string               `json:"necesidad"`
    Beneficio              string               `json:"beneficio"`
    Prioridad              string               `json:"prioridad"` // must|should|could|wont
    Estimacion             string               `json:"estimacion"`// XS|S|M|L|XL
    Dependencias           []string             `json:"dependencias"` // HU-XXX ids
    CriteriosAceptacion    []CriterioAceptacion `json:"criterios_aceptacion"`
    RequisitosRelacionados []string             `json:"requisitos_relacionados"`
    Tecnica                AspectosTecnicos     `json:"tecnica"`
}
```

- **Backward compatibility for `criterios_aceptacion`:** custom `UnmarshalJSON` on
  `CriterioAceptacion` accepting either an object or a plain string (string lands in
  `Entonces` with `Dado`/`Cuando` empty). Old extraction.json files keep validating.
- `Validate()`: new fields are optional (empty allowed) except structural rules —
  `prioridad`/`estimacion` must be empty or one of the enum values; `dependencias` and
  `actor_id` must match `HU-\d{3}` / an existing actor id when non-empty (warn-level: a
  dangling reference is a validation *error*, matching the existing strictness for IDs).
- `JSONSchema`: extend the `historias_usuario` items schema to match, with `description`
  strings on every new property (they instruct the extraction agent). `required` for
  items stays `[id, rol, necesidad, beneficio]` — new fields encouraged, not gated.
- Update `schema_test.go`: legacy string criteria, enum rejection, dangling dependency.

### E2. Extraction prompt rewrite (`internal/extract/extract.go`)

Rewrite `systemPromptTemplate` (and thereby the builtin the D-phase library shows) to
include, in Spanish, matching the existing tone:

- **INVEST checklist** stated as generation rules: independiente (minimize
  `dependencias`, list them when unavoidable), negociable (capture intent, not UI
  prescriptions), valiosa (`beneficio` must state user/business value, never a system
  behavior restated), estimable (if a story can't be estimated, it's too vague — split
  it), pequeña (one capability per story; split guidance: by workflow step, by
  actor, by CRUD operation, by happy-path vs. error handling), testeable (every
  criterion observable/verifiable).
- **Criteria rules:** Given/When/Then objects; every story needs ≥1 happy-path criterion
  and ≥1 negative/edge criterion; criteria must be unambiguous (no "adecuado",
  "correcto", "apropiado"); measurable thresholds where the source docs give them.
- **Persona rules:** `rol` must correspond to a defined actor; set `actor_id`; no generic
  "usuario" if the docs distinguish actor types.
- **Priority/estimation rules:** MoSCoW from document emphasis and scope statements;
  t-shirt estimation from apparent complexity; explicit instruction to leave empty rather
  than invent when the source gives no signal.
- **Technical extraction rules:** fill `tecnica` only from information actually present
  in the docs (named components, data entities, integrations, constraints from
  `restricciones_tecnicas` that bind this story) — never invent a stack.

### E3. Vault template + round-trip parser

`internal/vault/templates/historia_usuario.tmpl` v2:

- Frontmatter becomes the machine-readable carrier (this is what fixes scan.go fragility):

  ```yaml
  ---
  id: HU-001
  tipo: historia-usuario
  tags: [historia-usuario]
  estado: extraido
  actor: ACT-001
  rol: <rol>
  necesidad: <necesidad>
  beneficio: <beneficio>
  prioridad: must
  estimacion: M
  dependencias: [HU-002]
  ---
  ```

  (String values YAML-quoted via a small `yamlEscape` template func added in
  `internal/vault/templates.go` — rol/necesidad/beneficio are free prose.)
- Body keeps the human heading `# HU-001 — Como … quiero … para …`, renders criteria as
  `**Dado** … **Cuando** … **Entonces** …` bullets (plain bullet when only `Entonces` is
  set), adds `## Aspectos técnicos` (notas, componentes, entidades, dependencias técnicas
  — section omitted entirely when all empty), keeps `## Relacionado` and adds
  `[[...]]` links to dependency HU notes.
- `internal/review/scan.go`: parse frontmatter first (hand-rolled key: value / key: [a, b]
  scanner is enough for the fields we write — avoid a YAML dependency; document that
  hand-edited exotic YAML isn't supported), fall back to the existing H1 regex for
  legacy notes. Criteria parsing recognizes both the new Gherkin bullets and the old
  plain bullets. Extract persona/goal/value from frontmatter when present.
- `internal/vault` tests + `scan_test.go`: golden-file tests for v2 note rendering,
  round-trip test (render v2 → scan → fields intact), legacy-note regression test.

### E4. DB + seed + API + UI carry-through

- `internal/db/schema.go`: additive columns on `stories` — `priority TEXT NOT NULL
  DEFAULT ''`, `estimate TEXT NOT NULL DEFAULT ''`, `dependencies TEXT NOT NULL DEFAULT
  '[]'`, `technical TEXT NOT NULL DEFAULT '{}'` (JSON blobs; SQLite, single-user — no
  need for join tables). Applied via a tiny `ensureColumn(conn, table, col, ddl)` helper
  using `PRAGMA table_info`, keeping the no-migration-framework property.
- `internal/review/seed.go` + `scan.go` upsert: populate the new columns; criteria stored
  as rendered Gherkin lines (`Dado X, cuando Y, entonces Z`) in the existing `criteria`
  text column so review prompts and existing UI keep working unchanged.
- `internal/review/store.go`: extend `Story` struct + `storyColumns` + scanners.
- `internal/review/prompts.go` `storyJSON`: include priority/estimate/dependencies/
  technical so validate/translate/document/edge_cases prompts see them.
- Review prompt upgrades (builtins; D-phase overrides unaffected):
  - `validate`: dimensions become 10 — add `criteria_testability` and
    `technical_readiness` to the existing 8; total 0–20;
    `scoreToCompleteness` divisor updated (read total dimensions from the parsed result
    count rather than a hardcoded 16, so old stored outputs still display correctly).
  - `translate`: input JSON now carries `tecnica` — instruct the spec to honor named
    components/entities as constraints.
  - `edge_cases`: instruct that stated dependencies and integrations are prime
    edge-case sources.
- `parse.go`: accept the 10-dimension validate output; tolerate 8 (legacy) by scoring
  against the dimensions present. Update `parse_test.go`.
- API DTOs (`review_handler.go`) + story detail page: show priority badge, estimate,
  dependency chips (clickable → that story), and an "Aspectos técnicos" card.
- Board card (`pipeline.jsx`): priority badge + goal snippet (see F, but the data
  plumbing lands here).

**Phase E acceptance:** full pipeline run on a sample doc set produces v2 extraction.json
(validated), v2 vault notes, seeded stories with new fields visible in UI; re-scanning a
v1 (legacy) vault still works; validate mode round-trips with 10 dimensions; all existing
tests updated and green.

---

## Phase F — Frontend polish ✅ DONE

**Goal:** outputs become readable documents instead of raw dumps; the board scales past a
handful of stories; interaction details stop feeling prototype-y.

### F1. Rich output rendering (story detail)

- Vendor a small markdown renderer (marked or micromark, pinned, bundled by esbuild) +
  sanitize (escape raw HTML — render as text) since output files are hand-supplied.
- `translate`/`document` outputs render as formatted markdown (headings, tables, code
  blocks with the existing `sf-codeblock` styling) with a "Ver original" toggle back to
  raw text.
- `validate` output renders as a visual panel: total score dial (reuse `ScoreBar`),
  per-dimension grid (name, 0–2 dots, comment), readiness badge
  (`ready`/`needs_refinement`/`blocked` → ok/warn/bad variants), blocking issues as a
  red-bordered list, `rewritten_goal` callout when non-empty. Raw JSON behind a toggle.
- `edge_cases` output renders as a table with risk-colored badges (critical/high → bad,
  medium → warn, low → dim) and test-type chips. Raw JSON behind a toggle.

### F2. Board & list usability

- Filter bar above the board: free-text search (matches hu_id/persona/goal) +
  platform `<select>` (populated from the distinct platforms in the list response —
  today multiple platforms interleave in one board with no way to tell them apart).
- Card v2: priority badge (E), goal snippet (2-line clamp) under the persona, platform
  shown when >1 platform present.
- Column headers: per-column average completeness next to count.
- List view: sortable columns (status, completeness), same filter bar.

### F3. Interaction polish

- Toast system: small `useToasts` context + fixed-position stack; replaces `VaultBar`'s
  inline flash note and confirms actions (result detected, prompt copied, override
  saved, scan finished). Errors stay inline where they are actionable.
- Keyboard: `Esc` navigates story detail → board; `/` focuses board search.
- URL state: adopt `location.hash` routing (`#/ingest`, `#/pipeline`, `#/story/<id>`,
  `#/library`) so reload and back/forward don't dump the user back to Ingest. Small
  hand-rolled hash router in `main.jsx` — no dependency.
- Language consistency pass: UI copy is currently mixed English/Spanish ("Ingest",
  "Waiting on extraction" vs. "Validada", "Nada acá"). Standardize all UI chrome to
  Spanish (the product's working language), keeping technical identifiers as-is. Single
  `strings.js` module so a future locale switch is mechanical.
- Empty states: consistent icon + one-liner + primary action across board, library,
  detail (pattern already exists in `VaultPicker` — extract and reuse).

**Phase F acceptance:** validate/edge-cases outputs readable without parsing JSON by eye;
board filterable with 50+ stories across 2+ platforms; reload preserves location; UI copy
uniformly Spanish.

---

## Cross-cutting rules

- **Testing:** every phase keeps `go build ./... && go vet ./... && go test ./... &&
  gofmt -l .` clean. New Go behavior gets table-driven tests next to existing ones
  (`store_test`, `scan_test`, `parse_test`, `schema_test`, handler tests via `httptest`).
  Frontend has no test harness; UI phases are verified by driving the real app
  (`go run ./cmd/telar`) against a scratch vault.
- **No new heavyweight dependencies:** esbuild (build-time only), vendored
  React/fonts/icons, one small markdown renderer (F). No ORM, no migration framework, no
  router library, no YAML library.
- **Hand-off contract stability:** PROMPT.md package paths and result-file names
  (`extraction.json`, `output.json`/`output.md`) never change — external agent sessions
  and half-finished hand-offs must survive upgrades. Prompt *content* may change (D/E).
- **Legacy vault compatibility:** every reader (scan.go, schema.Validate, parse.go)
  accepts v1 artifacts forever; only writers move to v2.

## Sequencing & estimates

| Phase | Depends on | Size | Ships independently | Status |
|-------|-----------|------|---------------------|--------|
| A — build + load time | — | M | yes | ✅ done |
| B — PromptHandoff | A | S | yes | ✅ done |
| C — ingest experience | A, B | M | yes | ✅ done |
| D — prompt library | A (UI), B (copy endpoints) | M | yes | ✅ done |
| E — story structure v2 | B (uses handoff), best after D (prompts centralized) | L | yes | ✅ done |
| F — polish | A–E (renders their data) | M | yes | ✅ done |

Recommended order: **A → B → C → D → E → F.** C and D are parallelizable after B.
