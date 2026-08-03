import { useEffect, useMemo, useRef, useState } from "react";
import { Icon, Seg, ScoreBar, ModeDots, SkeletonRows, EmptyState, useToasts } from "../components.jsx";
import { PIPELINE_STAGES, PRIORITY, STORY_STATUS } from "../constants.js";
import { STR } from "../strings.js";
import { useJSON, postJSON, invalidate } from "../api.js";

function PipelineStoryCard({ s, onOpenStory, showPlatform }) {
  const pr = PRIORITY[s.priority];
  return (
    <div className="sf-story-card" onClick={() => onOpenStory(s.id)}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 8 }}>
        <span className="sf-mono" style={{ fontSize: 11, color: "var(--text-3)" }}>{s.hu_id}</span>
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {pr && <span className={"sf-badge " + pr.variant} style={{ fontSize: 10 }}>{pr.label}</span>}
          <ModeDots done={s.modes_done} />
        </div>
      </div>
      <div style={{ fontSize: 13.5, fontWeight: 600, lineHeight: 1.4, marginBottom: s.goal ? 4 : 10 }}>{s.persona || "—"}</div>
      {s.goal && (
        <div
          className="sf-sub"
          style={{
            fontSize: 12, lineHeight: 1.4, marginBottom: 10,
            display: "-webkit-box", WebkitLineClamp: 2, WebkitBoxOrient: "vertical", overflow: "hidden",
          }}
        >
          {s.goal}
        </div>
      )}
      {showPlatform && (
        <div className="sf-mono" style={{ fontSize: 10.5, color: "var(--text-3)", marginBottom: 8, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
          {s.platform}
        </div>
      )}
      <ScoreBar score={s.completeness} />
    </div>
  );
}

function PipelineBoard({ stories, onOpenStory, showPlatform }) {
  return (
    <div className="sf-board">
      {PIPELINE_STAGES.map((st) => {
        const items = stories.filter((s) => s.status === st.id);
        const avg = items.length ? Math.round(items.reduce((a, s) => a + s.completeness, 0) / items.length) : null;
        return (
          <div className="sf-col" key={st.id}>
            <div className="sf-col-head">
              <span className="dot" style={{ background: st.color }}></span>
              <span style={{ fontSize: 12.5, fontWeight: 600, color: "var(--text-2)" }}>{st.label}</span>
              <span className="n">
                {items.length}
                {avg !== null && <span title={STR.pipeline.stats.avgCompleteness}> · {avg}</span>}
              </span>
            </div>
            <div className="sf-col-body">
              {items.map((s) => (
                <PipelineStoryCard key={s.id} s={s} onOpenStory={onOpenStory} showPlatform={showPlatform} />
              ))}
              {!items.length && (
                <div style={{ border: "1.5px dashed var(--border-1)", borderRadius: "var(--r-md)", padding: "18px 12px", textAlign: "center", fontSize: 12, color: "var(--text-3)" }}>
                  {STR.pipeline.columnEmpty}
                </div>
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}

function PipelineListView({ stories, onOpenStory, showPlatform }) {
  const [sortKey, setSortKey] = useState("status");
  const [sortDir, setSortDir] = useState(1);

  const toggleSort = (key) => {
    if (sortKey === key) {
      setSortDir((d) => -d);
    } else {
      setSortKey(key);
      setSortDir(1);
    }
  };

  const statusOrder = PIPELINE_STAGES.map((s) => s.id);
  const sorted = useMemo(() => {
    const cmp = {
      status: (a, b) => statusOrder.indexOf(a.status) - statusOrder.indexOf(b.status),
      completeness: (a, b) => a.completeness - b.completeness,
    }[sortKey];
    return stories.slice().sort((a, b) => sortDir * cmp(a, b));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [stories, sortKey, sortDir]);

  const arrow = (key) => (sortKey === key ? (sortDir === 1 ? " ↑" : " ↓") : "");
  const sortableTh = (key, label, width) => (
    <th style={{ width, cursor: "pointer", userSelect: "none" }} onClick={() => toggleSort(key)}>
      {label}{arrow(key)}
    </th>
  );

  const cols = STR.pipeline.cols;
  return (
    <div className="sf-card flush">
      <table className="sf-table">
        <thead>
          <tr>
            <th>{cols.hu}</th>
            <th>{cols.persona}</th>
            {showPlatform && <th>{cols.platform}</th>}
            {sortableTh("status", cols.status, 130)}
            {sortableTh("completeness", cols.completeness, 150)}
            <th style={{ width: 90 }}>{cols.modes}</th>
          </tr>
        </thead>
        <tbody>
          {sorted.map((s) => {
            const st = STORY_STATUS[s.status] || { label: s.status, variant: "dim" };
            return (
              <tr key={s.id} onClick={() => onOpenStory(s.id)}>
                <td className="sf-mono">{s.hu_id}</td>
                <td>{s.persona}</td>
                {showPlatform && <td className="sf-mono" style={{ fontSize: 12 }}>{s.platform}</td>}
                <td><span className={"sf-badge " + st.variant}>{st.label}</span></td>
                <td><ScoreBar score={s.completeness} /></td>
                <td><ModeDots done={s.modes_done} /></td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

async function pickFolder() {
  const res = await fetch("/api/pick-folder");
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || "No se pudo abrir el selector de carpetas.");
  return data.path || "";
}

async function switchVault(dir) {
  const data = await postJSON("/api/vault", { dir });
  return data;
}

async function rescanVault() {
  const res = await fetch("/api/vault/scan", { method: "POST" });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || "No se pudo escanear el vault.");
  return data;
}

function VaultPicker({ onReady }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const toast = useToasts();

  const pick = async () => {
    setBusy(true);
    setError("");
    try {
      const path = await pickFolder();
      if (!path) return; // cancelled
      const data = await switchVault(path);
      toast(STR.toasts.scanDone(data.created, data.updated));
      onReady(data);
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <EmptyState
      icon="folder-open"
      text={STR.vault.pickIntro}
      action={busy ? STR.vault.picking : STR.vault.pick}
      actionIcon="folder-open"
      onAction={pick}
      busy={busy}
    >
      {error && (
        <div className="sf-error" style={{ marginTop: 16, textAlign: "left" }}>
          <Icon name="alert-triangle" /><span>{error}</span>
        </div>
      )}
    </EmptyState>
  );
}

function VaultBar({ vault, onReady }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const toast = useToasts();

  const change = async () => {
    setBusy(true);
    setError("");
    try {
      const path = await pickFolder();
      if (!path) return;
      const data = await switchVault(path);
      onReady(data);
      toast(STR.toasts.scanDone(data.created, data.updated));
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setBusy(false);
    }
  };

  const rescan = async () => {
    setBusy(true);
    setError("");
    try {
      const data = await rescanVault();
      onReady(data);
      toast(STR.toasts.scanDone(data.created, data.updated));
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="sf-card" style={{ display: "flex", alignItems: "center", gap: 14, marginBottom: 18 }}>
      <Icon name="folder" style={{ fontSize: 18, color: "var(--text-3)" }} />
      <div style={{ flex: 1, minWidth: 0 }}>
        <div className="sf-micro">{STR.vault.label}</div>
        <div className="sf-mono" style={{ fontSize: 12.5, color: "var(--text-2)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
          {vault.dir}
        </div>
      </div>
      {error && <span className="sf-sub" style={{ fontSize: 12, color: "var(--bad)" }}>{error}</span>}
      <button className="sf-btn sm" disabled={busy} onClick={rescan}><Icon name="refresh" /> {STR.vault.scan}</button>
      <button className="sf-btn sm secondary" disabled={busy} onClick={change}>{STR.vault.change}</button>
    </div>
  );
}

// FilterBar: free-text search over hu_id/persona/goal plus a platform
// select (only shown when the list spans more than one platform) —
// fableplan Phase F2.
function FilterBar({ query, setQuery, platform, setPlatform, platforms, searchRef }) {
  return (
    <div style={{ display: "flex", gap: 10, marginBottom: 16, alignItems: "center", flexWrap: "wrap" }}>
      <input
        ref={searchRef}
        className="sf-input"
        style={{ maxWidth: 340 }}
        type="text"
        placeholder={STR.pipeline.searchPlaceholder}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={(e) => { if (e.key === "Escape") { setQuery(""); e.target.blur(); } }}
      />
      {platforms.length > 1 && (
        <select className="sf-select" style={{ maxWidth: 280 }} value={platform} onChange={(e) => setPlatform(e.target.value)}>
          <option value="">{STR.pipeline.allPlatforms}</option>
          {platforms.map((p) => <option key={p} value={p}>{p}</option>)}
        </select>
      )}
    </div>
  );
}

export function PipelinePage({ onOpenStory }) {
  const vaultQ = useJSON("/api/vault");
  const [view, setView] = useState("kanban");
  const [query, setQuery] = useState("");
  const [platform, setPlatform] = useState("");
  const searchRef = useRef(null);
  const storiesEnabled = !!(vaultQ.data && vaultQ.data.selected);
  const storiesQ = useJSON("/api/review/stories", { enabled: storiesEnabled });

  // "/" focuses the board search (fableplan Phase F3).
  useEffect(() => {
    const onKey = (e) => {
      const tag = (e.target.tagName || "").toLowerCase();
      if (e.key === "/" && tag !== "input" && tag !== "textarea" && tag !== "select") {
        e.preventDefault();
        if (searchRef.current) searchRef.current.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const onVaultReady = async () => {
    invalidate("/api/vault");
    invalidate("/api/review/stories");
    await Promise.all([vaultQ.reload(), storiesQ.reload()]);
  };

  const head = (
    <div className="sf-pagehead">
      <div>
        <div className="sf-h1">{STR.pipeline.title}</div>
        <div className="sf-sub">{STR.pipeline.subtitle}</div>
      </div>
      {storiesEnabled && (
        <div style={{ display: "flex", gap: 10, alignItems: "center" }}>
          <Seg
            options={[
              { value: "kanban", label: STR.pipeline.board, icon: "layout-kanban" },
              { value: "list", label: STR.pipeline.list, icon: "list" },
            ]}
            value={view} onChange={setView}
          />
          <button className="sf-btn" onClick={() => { invalidate("/api/review/stories"); storiesQ.reload(); }}>
            <Icon name="refresh" /> {STR.pipeline.refresh}
          </button>
        </div>
      )}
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
        <VaultPicker onReady={onVaultReady} />
      </div>
    );
  }

  const stories = storiesQ.data || [];
  const platforms = [...new Set(stories.map((s) => s.platform))].sort();
  const showPlatform = platforms.length > 1;

  const q = query.trim().toLowerCase();
  const filtered = stories.filter((s) => {
    if (platform && s.platform !== platform) return false;
    if (!q) return true;
    return (
      (s.hu_id || "").toLowerCase().includes(q) ||
      (s.persona || "").toLowerCase().includes(q) ||
      (s.goal || "").toLowerCase().includes(q)
    );
  });

  const total = filtered.length;
  const avgCompleteness = total ? Math.round(filtered.reduce((a, s) => a + s.completeness, 0) / total) : 0;
  const validated = filtered.filter((s) => s.status !== "draft").length;
  const documented = filtered.filter((s) => (s.modes_done || []).includes("document")).length;

  return (
    <div className="sf-page wide">
      {head}

      <VaultBar vault={vaultQ.data} onReady={onVaultReady} />

      {storiesQ.loading && !storiesQ.data ? (
        <SkeletonRows rows={4} />
      ) : (
        <>
          {stories.length > 0 && (
            <FilterBar
              query={query} setQuery={setQuery}
              platform={platform} setPlatform={setPlatform}
              platforms={platforms} searchRef={searchRef}
            />
          )}

          {filtered.length > 0 && (
            <div className="sf-stats">
              <div className="sf-stat">
                <div className="sf-micro">{STR.pipeline.stats.stories}</div>
                <div className="v">{total}</div>
              </div>
              <div className="sf-stat">
                <div className="sf-micro">{STR.pipeline.stats.avgCompleteness}</div>
                <div className="v">{avgCompleteness}<span style={{ fontSize: 14, color: "var(--text-3)" }}>/100</span></div>
              </div>
              <div className="sf-stat">
                <div className="sf-micro">{STR.pipeline.stats.validated}</div>
                <div className="v">{validated}</div>
              </div>
              <div className="sf-stat">
                <div className="sf-micro">{STR.pipeline.stats.documented}</div>
                <div className="v">{documented}</div>
              </div>
            </div>
          )}

          {storiesQ.error && (
            <div className="sf-error">
              <Icon name="alert-triangle" />
              <span>{storiesQ.error}</span>
            </div>
          )}

          {stories.length === 0 && !storiesQ.error && (
            <EmptyState icon="layout-kanban" text={STR.pipeline.empty} />
          )}

          {stories.length > 0 && filtered.length === 0 && (
            <EmptyState icon="list" text={STR.pipeline.emptyFiltered} />
          )}

          {filtered.length > 0 && (
            view === "kanban"
              ? <PipelineBoard stories={filtered} onOpenStory={onOpenStory} showPlatform={showPlatform} />
              : <PipelineListView stories={filtered} onOpenStory={onOpenStory} showPlatform={showPlatform} />
          )}
        </>
      )}
    </div>
  );
}
