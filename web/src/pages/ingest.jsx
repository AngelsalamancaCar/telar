import { useEffect, useRef, useState } from "react";
import { Icon, FolderField, StageTracker, PromptHandoff, buildAgentPrompt, useToasts } from "../components.jsx";
import { LANGUAGES } from "../constants.js";
import { STR } from "../strings.js";
import { getJSON, postJSON } from "../api.js";

const ROUTE_BADGE = {
  native_pdf: { label: "PDF nativo", variant: "info" },
  native_image: { label: "Imagen nativa", variant: "info" },
  liteparse: { label: "LiteParse", variant: "accent" },
  unsupported: { label: "No soportado", variant: "warn" },
};

export function IngestPage() {
  const [inputDir, setInputDir] = useState("");
  const [vaultDir, setVaultDir] = useState("");
  const [language, setLanguage] = useState("es");
  const [force, setForce] = useState(false);
  const [starting, setStarting] = useState(false);
  const [status, setStatus] = useState(null);
  const [error, setError] = useState("");
  const [settings, setSettings] = useState({ default_input_dir: "", default_vault_dir: "", recent_runs: [] });
  const [preview, setPreview] = useState(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [previewError, setPreviewError] = useState("");
  const toast = useToasts();

  const pollRef = useRef(null);
  const stopPolling = () => {
    if (pollRef.current) {
      clearInterval(pollRef.current);
      pollRef.current = null;
    }
  };
  const startPolling = () => {
    stopPolling();
    pollRef.current = setInterval(async () => {
      try {
        const snap = await getJSON("/api/pipeline/status");
        setStatus(snap);
        if (!snap.running) stopPolling();
      } catch (e) {
        // transient network hiccup — next tick will retry
      }
    }, 1000);
  };

  // On mount: load persisted defaults + recent runs, then recover any
  // in-flight or last-finished run from the status endpoint (covers a page
  // reload mid-run — see fableplan.md Phase C1 acceptance).
  useEffect(() => {
    (async () => {
      try {
        const s = await getJSON("/api/settings");
        setSettings(s);
        if (s.default_input_dir) setInputDir(s.default_input_dir);
        if (s.default_vault_dir) setVaultDir(s.default_vault_dir);
      } catch (e) {
        // no persisted defaults yet — fields just stay empty
      }

      try {
        const snap = await getJSON("/api/pipeline/status");
        setStatus(snap);
        if (snap.input_dir) setInputDir(snap.input_dir);
        if (snap.vault_dir) setVaultDir(snap.vault_dir);
        if (snap.language) setLanguage(snap.language);
        if (snap.running) startPolling();
      } catch (e) {
        // nothing has run yet on this server instance
      }
    })();
    return stopPolling;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Pre-run input preview (debounced): shows how internal/diagnose would
  // route every file in inputDir before the user clicks "Run pipeline".
  useEffect(() => {
    if (!inputDir) {
      setPreview(null);
      setPreviewError("");
      return;
    }
    setPreviewLoading(true);
    const id = setTimeout(async () => {
      try {
        const entries = await postJSON("/api/diagnose", { input_dir: inputDir });
        setPreview(entries);
        setPreviewError("");
      } catch (e) {
        setPreview(null);
        setPreviewError(String(e.message || e));
      } finally {
        setPreviewLoading(false);
      }
    }, 400);
    return () => clearTimeout(id);
  }, [inputDir]);

  const saveDefault = async (key, value) => {
    const next = { ...settings, [key]: value };
    setSettings(next);
    try {
      await fetch("/api/settings", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(next),
      });
    } catch (e) {
      // best-effort — the run itself doesn't depend on this persisting
    }
  };

  const applyRecent = (r) => {
    setInputDir(r.input_dir);
    setVaultDir(r.vault_dir);
    if (r.language) setLanguage(r.language);
  };

  const run = async () => {
    setStarting(true);
    setError("");
    try {
      await postJSON("/api/pipeline/run", { input_dir: inputDir, vault_dir: vaultDir, language, force });
      toast(STR.toasts.runStarted);
      startPolling();
      const snap = await getJSON("/api/pipeline/status");
      setStatus(snap);
      if (!snap.running) stopPolling();
      try {
        setSettings(await getJSON("/api/settings"));
      } catch (e) {
        // recent-runs list just won't refresh instantly — not fatal
      }
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setStarting(false);
    }
  };

  const running = !!(status && status.running);
  const waitingExtract = !!(status && status.waiting_extract);
  const done = !!(status && status.result && status.result.done);
  const displayError = error || (status && status.error) || "";

  const buttonLabel = starting ? STR.ingest.starting : running ? STR.ingest.running : waitingExtract ? STR.ingest.continue : STR.ingest.run;
  const supportedCount = preview ? preview.filter((e) => e.route !== "unsupported").length : 0;
  const unsupportedCount = preview ? preview.filter((e) => e.route === "unsupported").length : 0;

  return (
    <div className="sf-page">
      <div className="sf-pagehead">
        <div>
          <div className="sf-h1">{STR.ingest.title}</div>
          <div className="sf-sub">{STR.ingest.subtitle}</div>
        </div>
      </div>

      <div style={{ display: "grid", gridTemplateColumns: "1.3fr 1fr", gap: 16, alignItems: "start" }}>
        <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
          <div className="sf-card">
            <FolderField
              label={STR.ingest.inputFolder}
              placeholder="/ruta/a/documentos/de/diseño"
              value={inputDir}
              onChange={setInputDir}
              isDefault={!!inputDir && inputDir === settings.default_input_dir}
              onSetDefault={(v) => saveDefault("default_input_dir", v)}
            />
            <FolderField
              label={STR.ingest.vaultFolder}
              placeholder="/ruta/al/vault/de/obsidian"
              value={vaultDir}
              onChange={setVaultDir}
              isDefault={!!vaultDir && vaultDir === settings.default_vault_dir}
              onSetDefault={(v) => saveDefault("default_vault_dir", v)}
            />
            <div className="sf-field">
              <label>{STR.ingest.outputLanguage}</label>
              <select className="sf-select" value={language} onChange={(e) => setLanguage(e.target.value)}>
                {LANGUAGES.map((l) => (
                  <option key={l.code} value={l.code}>{l.label} ({l.code})</option>
                ))}
              </select>
            </div>
            <label style={{ display: "flex", alignItems: "center", gap: 8, fontSize: 13, color: "var(--text-2)", marginBottom: 16, cursor: "pointer" }}>
              <input type="checkbox" checked={force} onChange={(e) => setForce(e.target.checked)} />
              {STR.ingest.forceRerun}
            </label>
            <button className="sf-btn primary" disabled={starting || running || !inputDir || !vaultDir} onClick={run}>
              <Icon name="player-play" /> {buttonLabel}
            </button>
            {preview && !previewLoading && (
              <div className="sf-sub" style={{ marginTop: 8 }}>
                {supportedCount} documento{supportedCount === 1 ? "" : "s"}
                {unsupportedCount > 0 ? `, ${unsupportedCount} no soportado${unsupportedCount === 1 ? "" : "s"}` : ""}
              </div>
            )}
          </div>

          {inputDir && (
            <div className="sf-card">
              <div className="sf-micro" style={{ marginBottom: 12 }}>{STR.ingest.preview}</div>
              {previewLoading && <div className="sf-sub">{STR.ingest.previewAnalyzing}</div>}
              {previewError && !previewLoading && (
                <div className="sf-error">
                  <Icon name="alert-triangle" /><span>{previewError}</span>
                </div>
              )}
              {!previewLoading && !previewError && preview && preview.length === 0 && (
                <div className="sf-sub">{STR.ingest.previewEmpty}</div>
              )}
              {!previewLoading && !previewError && preview && preview.length > 0 && (
                <table className="sf-table">
                  <thead>
                    <tr><th>{STR.ingest.fileCol}</th><th>{STR.ingest.routeCol}</th></tr>
                  </thead>
                  <tbody>
                    {preview.map((e) => {
                      const badge = ROUTE_BADGE[e.route] || { label: e.route, variant: "dim" };
                      return (
                        <tr key={e.file} style={{ cursor: "default" }}>
                          <td>
                            {e.file}
                            {e.route === "unsupported" && (
                              <div className="sf-sub" style={{ fontSize: 11.5 }}>{e.justification}</div>
                            )}
                          </td>
                          <td><span className={"sf-badge " + badge.variant}>{badge.label}</span></td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              )}
            </div>
          )}

          {settings.recent_runs && settings.recent_runs.length > 0 && (
            <div className="sf-card">
              <div className="sf-micro" style={{ marginBottom: 8 }}>{STR.ingest.recent}</div>
              <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                {settings.recent_runs.map((r, i) => (
                  <button
                    key={i}
                    type="button"
                    className="sf-btn sm"
                    style={{ justifyContent: "flex-start", textAlign: "left" }}
                    onClick={() => applyRecent(r)}
                  >
                    <Icon name="folder" />
                    <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{r.input_dir}</span>
                  </button>
                ))}
              </div>
            </div>
          )}

          {displayError && (
            <div className="sf-error">
              <Icon name="alert-triangle" />
              <span>{displayError}</span>
            </div>
          )}

          {waitingExtract && (
            <PromptHandoff
              title={STR.ingest.waitingExtract}
              promptUrl={`/api/pipeline/prompt?input_dir=${encodeURIComponent(inputDir)}`}
              resultPath={status.result_path}
              wrapperPrompt={buildAgentPrompt(status.prompt_path, status.result_path)}
              onResultReady={run}
              resumeLabel={STR.ingest.continue}
            />
          )}

          {done && (
            <div className="sf-card">
              <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 8 }}>
                <span className="sf-badge ok">{STR.ingest.done}</span>
                <span className="sf-h2">{STR.ingest.vaultCreated}</span>
              </div>
              <div className="sf-sub">
                {STR.ingest.vaultCreatedAt} <code className="sf-mono">{status.result.vault_dir}</code>
              </div>
            </div>
          )}
        </div>

        <StageTracker stages={status ? status.stages : null} running={running} startedAt={status ? status.started_at : null} />
      </div>
    </div>
  );
}
