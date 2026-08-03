import { useState } from "react";
import { Icon, copyToClipboard, EmptyState, SkeletonLines, SkeletonRows, useToasts } from "../components.jsx";
import { LIBRARY_MODES } from "../constants.js";
import { STR } from "../strings.js";
import { useJSON, invalidate, putJSON, deleteJSON, getJSON } from "../api.js";

// highlightPlaceholders wraps every %s verb in a styled <mark> during
// render so an editor can see at a glance whether a hand-edited body still
// carries the right number of substitutions (fableplan.md Phase D4).
function highlightPlaceholders(body) {
  return body.split(/(%s)/g).map((part, i) =>
    part === "%s" ? (
      <mark
        key={i}
        className="sf-mono"
        style={{ background: "var(--accent-dim)", color: "var(--accent-bright)", padding: "0 2px", borderRadius: 3 }}
      >
        %s
      </mark>
    ) : (
      <span key={i}>{part}</span>
    )
  );
}

function PromptHistory({ mode }) {
  const { data, loading } = useJSON(`/api/library/prompts/${mode}/history`);
  if (loading && !data) return <SkeletonLines count={2} />;

  const history = data || [];
  if (!history.length) {
    return <div className="sf-sub" style={{ fontSize: 12, marginTop: 8 }}>Sin versiones anteriores.</div>;
  }
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 8, marginTop: 8 }}>
      {history.map((h) => (
        <div key={h.id} className="sf-codeblock" style={{ fontSize: 12 }}>
          <div className="sf-micro" style={{ marginBottom: 4 }}>{h.name || "(sin nombre)"} · {h.updated_at}</div>
          <div style={{ whiteSpace: "pre-wrap" }}>{h.body}</div>
        </div>
      ))}
    </div>
  );
}

function PromptCard({ mode, label, prompt, onSaved }) {
  const currentBody = prompt.override ? prompt.override.body : prompt.builtin_body;

  const [editing, setEditing] = useState(false);
  const [name, setName] = useState(prompt.override ? prompt.override.name : "");
  const [body, setBody] = useState(currentBody);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const toast = useToasts();

  const placeholderCount = (body.match(/%s/g) || []).length;
  const placeholderOK = placeholderCount === prompt.placeholders;

  const startEdit = () => {
    setName(prompt.override ? prompt.override.name : "");
    setBody(currentBody);
    setError("");
    setEditing(true);
  };

  const save = async () => {
    setSaving(true);
    setError("");
    try {
      await putJSON(`/api/library/prompts/${mode}`, { name, body });
      invalidate("/api/library/prompts");
      setEditing(false);
      toast(STR.toasts.overrideSaved);
      onSaved();
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setSaving(false);
    }
  };

  const revert = async () => {
    setSaving(true);
    setError("");
    try {
      await deleteJSON(`/api/library/prompts/${mode}`);
      invalidate("/api/library/prompts");
      setEditing(false);
      toast(STR.toasts.overrideReverted);
      onSaved();
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setSaving(false);
    }
  };

  const copy = async () => {
    await copyToClipboard(currentBody);
    toast(STR.toasts.copied);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="sf-card" style={{ marginBottom: 16 }}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 10, flexWrap: "wrap", gap: 8 }}>
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <span className="sf-h2">{label}</span>
          <span className={"sf-badge " + (prompt.override ? "accent" : "dim")}>
            {prompt.override ? "Personalizado" : "Builtin"}
          </span>
        </div>
        <div style={{ display: "flex", gap: 8 }}>
          <button className="sf-btn sm" onClick={copy}>
            <Icon name={copied ? "check" : "copy"} /> {copied ? "Copiado" : "Copiar"}
          </button>
          {!editing && (
            <button className="sf-btn sm secondary" onClick={startEdit}>Editar</button>
          )}
        </div>
      </div>

      {error && (
        <div className="sf-error" style={{ marginBottom: 10 }}>
          <Icon name="alert-triangle" /><span>{error}</span>
        </div>
      )}

      {!editing && (
        <pre className="sf-codeblock" style={{ whiteSpace: "pre-wrap", maxHeight: 280, overflow: "auto" }}>
          {highlightPlaceholders(currentBody)}
        </pre>
      )}

      {editing && (
        <div>
          <div className="sf-field" style={{ marginBottom: 8 }}>
            <label>Nombre (opcional)</label>
            <input className="sf-input" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="sf-field" style={{ marginBottom: 8 }}>
            <label>Cuerpo del prompt</label>
            <textarea
              className="sf-textarea sf-mono"
              style={{ minHeight: 220 }}
              value={body}
              onChange={(e) => setBody(e.target.value)}
            />
          </div>
          <div
            className="sf-sub"
            style={{ fontSize: 12, marginBottom: 10, color: placeholderOK ? "var(--text-3)" : "var(--bad)" }}
          >
            Marcadores %s: {placeholderCount} / {prompt.placeholders} requeridos
          </div>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
            <button className="sf-btn primary" disabled={saving || !placeholderOK} onClick={save}>
              {saving ? "Guardando…" : "Guardar"}
            </button>
            <button className="sf-btn secondary" disabled={saving} onClick={() => setEditing(false)}>Cancelar</button>
            {prompt.override && (
              <button className="sf-btn danger" disabled={saving} onClick={revert}>Revertir a builtin</button>
            )}
          </div>
          <div className="sf-sub" style={{ fontSize: 11.5, marginTop: 8 }}>
            Los cambios solo aplican a los paquetes generados de ahora en adelante — los PROMPT.md ya escritos
            en disco no se reescriben.
          </div>
        </div>
      )}

      <button className="sf-btn ghost sm" style={{ marginTop: 10 }} onClick={() => setShowHistory((v) => !v)}>
        {showHistory ? "Ocultar historial" : "Ver historial"}
      </button>
      {showHistory && <PromptHistory mode={mode} />}
    </div>
  );
}

function PromptsTab() {
  const { data, error, loading, reload } = useJSON("/api/library/prompts");

  if (loading && !data) return <SkeletonRows rows={5} />;
  if (error) {
    return (
      <div className="sf-error">
        <Icon name="alert-triangle" /><span>{error}</span>
      </div>
    );
  }

  const byMode = {};
  (data || []).forEach((p) => { byMode[p.mode] = p; });

  return (
    <div>
      {LIBRARY_MODES.map((m) => {
        const prompt = byMode[m.id];
        return prompt ? <PromptCard key={m.id} mode={m.id} label={m.label} prompt={prompt} onSaved={reload} /> : null;
      })}
    </div>
  );
}

function HandoffsTab({ onOpenStory }) {
  const { data, error, loading } = useJSON("/api/library/handoffs");
  const [copyingKey, setCopyingKey] = useState("");

  const copyPrompt = async (storyId, mode, key) => {
    setCopyingKey(key);
    try {
      const res = await getJSON(`/api/review/stories/${encodeURIComponent(storyId)}/prompt?mode=${encodeURIComponent(mode)}`);
      await copyToClipboard(res.content || "");
    } finally {
      setCopyingKey("");
    }
  };

  if (loading && !data) return <SkeletonRows rows={4} />;
  if (error) {
    return (
      <div className="sf-error">
        <Icon name="alert-triangle" /><span>{error}</span>
      </div>
    );
  }

  const items = data || [];
  if (!items.length) {
    return <EmptyState icon="copy" text={STR.library.noHandoffs} />;
  }

  return (
    <div className="sf-card flush">
      <table className="sf-table">
        <thead>
          <tr>
            <th>Plataforma</th>
            <th>HU</th>
            <th>Modo</th>
            <th>Fecha</th>
            <th style={{ width: 220 }}></th>
          </tr>
        </thead>
        <tbody>
          {items.map((it, i) => {
            const key = it.story_id + ":" + it.mode + ":" + i;
            const modeLabel = (LIBRARY_MODES.find((m) => m.id === it.mode) || {}).label || it.mode;
            return (
              <tr key={key} style={{ cursor: "default" }}>
                <td>{it.platform}</td>
                <td className="sf-mono">{it.hu_id}</td>
                <td>{modeLabel}</td>
                <td className="sf-mono" style={{ fontSize: 12 }}>{it.created_at}</td>
                <td style={{ display: "flex", gap: 8 }}>
                  <button className="sf-btn sm secondary" onClick={() => onOpenStory(it.story_id)}>Abrir historia</button>
                  <button className="sf-btn sm" disabled={copyingKey === key} onClick={() => copyPrompt(it.story_id, it.mode, key)}>
                    <Icon name="copy" /> {copyingKey === key ? "Copiando…" : "Copiar prompt"}
                  </button>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function LibraryPage({ onOpenStory }) {
  const vaultQ = useJSON("/api/vault");
  const [tab, setTab] = useState("prompts");

  const head = (
    <div className="sf-pagehead">
      <div>
        <div className="sf-h1">{STR.library.title}</div>
        <div className="sf-sub">{STR.library.subtitle}</div>
      </div>
    </div>
  );

  if (!vaultQ.data) {
    return (
      <div className="sf-page">
        {head}
        <SkeletonRows rows={4} />
      </div>
    );
  }

  if (!vaultQ.data.selected) {
    return (
      <div className="sf-page">
        {head}
        <EmptyState icon="books" text={STR.library.noVault} />
      </div>
    );
  }

  return (
    <div className="sf-page">
      {head}
      <div className="sf-tabs" style={{ marginBottom: 16 }}>
        <button className={"sf-tab" + (tab === "prompts" ? " on" : "")} onClick={() => setTab("prompts")}>{STR.library.tabs.prompts}</button>
        <button className={"sf-tab" + (tab === "handoffs" ? " on" : "")} onClick={() => setTab("handoffs")}>
          {STR.library.tabs.handoffs}
        </button>
      </div>

      {tab === "prompts" ? <PromptsTab /> : <HandoffsTab onOpenStory={onOpenStory} />}
    </div>
  );
}
