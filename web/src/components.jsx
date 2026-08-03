import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { Marked } from "marked";
import { STAGES, REVIEW_MODES } from "./constants.js";
import { STR } from "./strings.js";
import { getJSON } from "./api.js";

// ---------- markdown (fableplan Phase F1) ----------
// marked is vendored+pinned and bundled by esbuild (no CDN). Raw HTML in the
// source is escaped and rendered as text — output files are hand-supplied by
// external agents, so nothing they embed may reach the DOM as live markup.
// Links only keep their href for http(s)/anchor/relative targets.

function escapeHtml(s) {
  return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

const md = new Marked({ gfm: true });
md.use({
  renderer: {
    html(token) {
      return escapeHtml(token.text != null ? token.text : token.raw || "");
    },
    link(token) {
      if (/^(https?:|#|\/|\.)/i.test(token.href || "")) return false; // default rendering
      return escapeHtml(token.text || token.href || "");
    },
  },
});

// Markdown renders hand-supplied markdown (translate/document outputs) as
// formatted HTML inside a .sf-md block.
export function Markdown({ source }) {
  const html = md.parse(source || "", { async: false });
  return <div className="sf-md" dangerouslySetInnerHTML={{ __html: html }} />;
}

// ---------- toasts (fableplan Phase F3) ----------
// Small fixed-position confirmation stack. Confirmations only — errors stay
// inline next to the action that caused them, where they're actionable.

const ToastContext = createContext(null);
let toastSeq = 0;

export function ToastProvider({ children }) {
  const [toasts, setToasts] = useState([]);

  const push = useCallback((msg) => {
    const id = ++toastSeq;
    setToasts((t) => [...t, { id, msg }]);
    setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), 3200);
  }, []);

  return (
    <ToastContext.Provider value={push}>
      {children}
      <div className="sf-toasts">
        {toasts.map((t) => (
          <div key={t.id} className="sf-toast">
            <Icon name="check" style={{ color: "var(--ok)" }} />
            <span>{t.msg}</span>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}

// useToasts returns the push function; a no-op outside the provider so
// components stay testable/renderable in isolation.
export function useToasts() {
  return useContext(ToastContext) || (() => {});
}

// ---------- empty state (fableplan Phase F3) ----------
// The icon + one-liner + primary action pattern VaultPicker established,
// extracted for reuse across board/library/detail empty screens.

export function EmptyState({ icon = "notebook", text, action, actionIcon, onAction, busy, children }) {
  return (
    <div className="sf-empty">
      <Icon name={icon} />
      <p>{text}</p>
      {action && (
        <button className="sf-btn primary" disabled={busy} onClick={onAction}>
          <Icon name={actionIcon || "player-play"} /> {action}
        </button>
      )}
      {children}
    </div>
  );
}

// Icon renders one symbol from the vendored Tabler sprite (served locally at
// vendor/icons/tabler-sprite.svg) instead of a webfont glyph or CDN icon
// font — see fableplan.md Phase A2. Referencing the external sprite by URL
// (rather than inlining it into index.html) keeps the ~15-icon subset a
// single cacheable file instead of duplicated markup on every page.
export function Icon({ name, style }) {
  return (
    <svg className="ti-icon" style={style} aria-hidden="true">
      <use href={"vendor/icons/tabler-sprite.svg#ti-" + name}></use>
    </svg>
  );
}

export function NavBtn({ icon, label, active, disabled, onClick }) {
  return (
    <button className={"sf-nav-item" + (active ? " active" : "")} disabled={disabled} onClick={onClick}>
      <Icon name={icon} /><span>{label}</span>
    </button>
  );
}

export function Seg({ options, value, onChange }) {
  return (
    <div className="sf-seg">
      {options.map((o) => (
        <button key={o.value} className={value === o.value ? "on" : ""} onClick={() => onChange(o.value)}>
          {o.icon ? <Icon name={o.icon} /> : null}{o.label}
        </button>
      ))}
    </div>
  );
}

export function ScoreBar({ score }) {
  const color = score >= 80 ? "var(--ok)" : score >= 50 ? "var(--warn)" : "var(--bad)";
  return (
    <div className="sf-score">
      <div className="sf-score-track"><div className="sf-score-fill" style={{ width: score + "%", background: color }}></div></div>
      <span className="sf-score-num">{score}</span>
    </div>
  );
}

export function ModeDots({ done }) {
  return (
    <div style={{ display: "flex", gap: 4 }} title="Validar · Spec · Code · Edge cases">
      {REVIEW_MODES.map((m) => (
        <span
          key={m.id}
          title={m.label}
          style={{
            width: 7, height: 7, borderRadius: "50%",
            background: (done || []).includes(m.id) ? "var(--ok)" : "var(--bg-inset)",
            border: (done || []).includes(m.id) ? "none" : "1px solid var(--border-2)",
          }}
        ></span>
      ))}
    </div>
  );
}

const STAGE_BADGE = {
  pending: { label: "Pendiente", variant: "dim" },
  running: { label: "En curso", variant: "accent" },
  done: { label: "Listo", variant: "ok" },
  waiting: { label: "Esperando", variant: "warn" },
  error: { label: "Error", variant: "bad" },
};

// StageTracker renders all six pipeline stages against a live status list
// (pending/running/done/waiting/error per stage — see GET /api/pipeline/status),
// with a spinner on the running stage and a live elapsed-time counter while
// a run is active (fableplan.md Phase C1).
export function StageTracker({ stages, running, startedAt }) {
  const [elapsed, setElapsed] = useState(0);

  useEffect(() => {
    if (!running || !startedAt) return;
    const tick = () => setElapsed(Math.max(0, Math.floor((Date.now() - Date.parse(startedAt)) / 1000)));
    tick();
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [running, startedAt]);

  const statusFor = (id) => {
    const found = (stages || []).find((s) => s.stage === id);
    return (found && found.status) || "pending";
  };

  return (
    <div className="sf-card">
      <div className="sf-micro" style={{ marginBottom: 12, display: "flex", justifyContent: "space-between", alignItems: "center" }}>
        <span>{STR.stages.tracker}</span>
        {running && <span style={{ color: "var(--text-3)", fontWeight: 400 }}>{elapsed}s</span>}
      </div>
      <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
        {STAGES.map((s) => {
          const status = statusFor(s.id);
          const badge = STAGE_BADGE[status] || STAGE_BADGE.pending;
          return (
            <div key={s.id} style={{ display: "flex", alignItems: "center", justifyContent: "space-between", padding: "4px 0" }}>
              <span style={{ fontSize: 13.5 }}>{s.label}</span>
              <span className={"sf-badge " + badge.variant}>
                {status === "running" && <span className="sf-spinner"></span>}
                {badge.label}
              </span>
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function FolderField({ label, value, onChange, placeholder, isDefault, onSetDefault }) {
  const [picking, setPicking] = useState(false);

  const browse = async () => {
    setPicking(true);
    try {
      const res = await fetch("/api/pick-folder");
      const data = await res.json();
      if (res.ok && data.path) onChange(data.path);
    } catch (e) {
      // native picker failed to launch — the text field still works
    } finally {
      setPicking(false);
    }
  };

  return (
    <div className="sf-field">
      <label>{label}</label>
      <div className="sf-input-row">
        <input
          className="sf-input"
          type="text"
          placeholder={placeholder}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
        <button type="button" className="sf-iconbtn" title="Elegir carpeta…" disabled={picking} onClick={browse}>
          <Icon name="folder-open" />
        </button>
        <button
          type="button"
          className={"sf-iconbtn" + (isDefault ? " on" : "")}
          title={isDefault ? "Carpeta por defecto" : "Guardar como carpeta por defecto"}
          disabled={!value}
          onClick={() => onSetDefault(value)}
        >
          <Icon name={isDefault ? "pinned" : "pin"} />
        </button>
      </div>
    </div>
  );
}

export function buildAgentPrompt(promptPath, resultPath) {
  return (
    "Actúa como agente de Claude Code y hace lo siguiente:\n\n" +
    "1. Lee el archivo de instrucciones en:\n" +
    "   " + promptPath + "\n\n" +
    "2. Sigue esas instrucciones al pie de la letra y genera el resultado que piden.\n\n" +
    "3. Guarda el resultado final (JSON válido según el esquema del prompt) en esta ruta exacta, " +
    "creando el archivo si no existe:\n" +
    "   " + resultPath + "\n\n" +
    "No modifiques ni muevas ningún otro archivo."
  );
}

export async function copyToClipboard(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch (e) {
    const el = document.createElement("textarea");
    el.value = text;
    el.style.position = "fixed";
    el.style.opacity = "0";
    document.body.appendChild(el);
    el.select();
    document.execCommand("copy");
    document.body.removeChild(el);
    return true;
  }
}

// PromptHandoff is the one card every "carry this prompt to an external
// agent" moment renders (ingest's extract pause, each review ModeCard's
// waiting state) — full prompt preview, one-click copy, and silent
// auto-detection of the saved result file via promptUrl (one of the B1
// read-only endpoints), so the user never has to click "check again"
// unless they want to force an immediate re-check.
export function PromptHandoff({ title, promptUrl, resultPath, wrapperPrompt, onResultReady, resumeLabel = STR.handoff.resumeDefault }) {
  const [content, setContent] = useState("");
  const [detected, setDetected] = useState(false);
  const [resuming, setResuming] = useState(false);
  const [error, setError] = useState("");
  const [copiedWrapper, setCopiedWrapper] = useState(false);
  const [copiedFull, setCopiedFull] = useState(false);
  const toast = useToasts();

  useEffect(() => {
    let cancelled = false;
    let notified = false;
    let interval;

    const poll = async () => {
      try {
        const data = await getJSON(promptUrl);
        if (cancelled) return;
        setContent(data.content || "");
        if (data.result_exists && !notified) {
          notified = true;
          clearInterval(interval);
          setDetected(true);
          toast(STR.toasts.resultDetected);
          await onResultReady();
        }
      } catch (e) {
        if (!cancelled) setError(String(e.message || e));
      }
    };

    poll();
    interval = setInterval(poll, 3000);

    return () => { cancelled = true; clearInterval(interval); };
  }, [promptUrl]);

  const resume = async () => {
    setResuming(true);
    setError("");
    try {
      await onResultReady();
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setResuming(false);
    }
  };

  const copy = async (text, setCopied) => {
    await copyToClipboard(text);
    toast(STR.toasts.copied);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="sf-card">
      {error && (
        <div className="sf-error" style={{ marginBottom: 12 }}>
          <Icon name="alert-triangle" /><span>{error}</span>
        </div>
      )}

      <div className="sf-h2" style={{ marginBottom: 8 }}>{title}</div>
      <div className="sf-sub" style={{ marginBottom: 12 }}>
        Copiá el prompt de abajo y pegalo en una sesión de Claude Code (u otro agente). En cuanto guarde el
        resultado en <code className="sf-mono">{resultPath}</code>, esta tarjeta lo va a detectar sola.
      </div>

      <div className="sf-micro" style={{ marginBottom: 4 }}>Prompt para el agente</div>
      <pre className="sf-codeblock" style={{ whiteSpace: "pre-wrap", marginBottom: 8 }}>{wrapperPrompt}</pre>
      <button className="sf-btn" style={{ marginBottom: 12 }} onClick={() => copy(wrapperPrompt, setCopiedWrapper)}>
        <Icon name={copiedWrapper ? "check" : "copy"} /> {copiedWrapper ? "Copiado" : "Copiar prompt"}
      </button>

      <details style={{ marginBottom: 16 }}>
        <summary style={{ cursor: "pointer", fontSize: 12.5, color: "var(--text-2)" }}>Ver PROMPT.md completo</summary>
        <pre className="sf-codeblock" style={{ whiteSpace: "pre-wrap", marginTop: 8, maxHeight: 320, overflow: "auto" }}>
          {content || "Cargando…"}
        </pre>
        <button className="sf-btn sm" disabled={!content} onClick={() => copy(content, setCopiedFull)}>
          <Icon name={copiedFull ? "check" : "copy"} /> {copiedFull ? "Copiado" : "Copiar PROMPT.md"}
        </button>
      </details>

      {detected && (
        <div className="sf-badge ok" style={{ marginBottom: 12 }}>
          <Icon name="check" /> Resultado detectado
        </div>
      )}

      <div>
        <button className="sf-btn primary" disabled={resuming} onClick={resume}>
          <Icon name="check" /> {resuming ? "Revisando…" : resumeLabel}
        </button>
      </div>
    </div>
  );
}

// ---------- skeletons (shown only on cold cache, see api.js useJSON) ----------

export function SkeletonLines({ count = 3, height = 13 }) {
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
      {Array.from({ length: count }).map((_, i) => (
        <div key={i} className="sf-skel" style={{ height, width: i === count - 1 ? "60%" : "100%" }}></div>
      ))}
    </div>
  );
}

export function SkeletonCard({ lines = 3 }) {
  return (
    <div className="sf-card">
      <SkeletonLines count={lines} />
    </div>
  );
}

export function SkeletonRows({ rows = 4 }) {
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 9 }}>
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className="sf-skel" style={{ height: 64, borderRadius: "var(--r-md)" }}></div>
      ))}
    </div>
  );
}
