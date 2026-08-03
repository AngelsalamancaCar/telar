import { useEffect, useState } from "react";
import { Icon, Markdown, ScoreBar, buildAgentPrompt, PromptHandoff, SkeletonCard } from "../components.jsx";
import { PRIORITY, REVIEW_MODES, STORY_STATUS } from "../constants.js";
import { STR } from "../strings.js";
import { useJSON, invalidate } from "../api.js";

// ---------- rich output views (fableplan Phase F1) ----------

// ViewToggle is the shared "formatted <-> raw" segmented switch every
// output renderer offers.
function ViewToggle({ raw, setRaw, rawLabel = STR.story.viewRaw, richLabel = STR.story.viewFormatted }) {
  return (
    <div className="sf-seg" style={{ marginBottom: 10 }}>
      <button className={!raw ? "on" : ""} onClick={() => setRaw(false)}>{richLabel}</button>
      <button className={raw ? "on" : ""} onClick={() => setRaw(true)}>{rawLabel}</button>
    </div>
  );
}

function RawBlock({ children }) {
  return (
    <pre className="sf-codeblock" style={{ whiteSpace: "pre-wrap", maxHeight: 420, overflow: "auto" }}>
      {children}
    </pre>
  );
}

// MarkdownOutput: translate/document results — formatted markdown with a
// "Ver original" toggle back to the raw text.
function MarkdownOutput({ text }) {
  const [raw, setRaw] = useState(false);
  return (
    <div>
      <ViewToggle raw={raw} setRaw={setRaw} />
      {raw ? <RawBlock>{text}</RawBlock> : (
        <div style={{ maxHeight: 480, overflow: "auto" }}><Markdown source={text} /></div>
      )}
    </div>
  );
}

// scoreDots renders one dimension's 0-2 score as filled/half/empty dots.
function ScoreDots({ score }) {
  return (
    <span className="sf-dots">
      {[0, 1].map((i) => (
        <i key={i} className={score >= i + 1 ? "full" : score > i ? "half" : ""}></i>
      ))}
    </span>
  );
}

// ValidateOutputView: total score dial, per-dimension grid, readiness badge,
// blocking issues, rewritten-goal callout. Raw JSON behind the toggle.
function ValidateOutputView({ output }) {
  const [raw, setRaw] = useState(false);
  const data = output || {};
  const dims = Object.entries(data.dimension_scores || {});
  const maxScore = dims.length ? dims.length * 2 : 16;
  const pct = maxScore ? Math.round(((data.total_score || 0) / maxScore) * 100) : 0;
  const readiness = STR.story.readiness[data.readiness] || { label: data.readiness || "—", variant: "dim" };

  if (raw) {
    return (
      <div>
        <ViewToggle raw={raw} setRaw={setRaw} richLabel={STR.story.viewPanel} rawLabel={STR.story.viewJSON} />
        <RawBlock>{JSON.stringify(data, null, 2)}</RawBlock>
      </div>
    );
  }

  return (
    <div>
      <ViewToggle raw={raw} setRaw={setRaw} richLabel={STR.story.viewPanel} rawLabel={STR.story.viewJSON} />

      <div style={{ display: "flex", alignItems: "center", gap: 14, marginBottom: 14 }}>
        <div style={{ flex: 1 }}>
          <div className="sf-micro" style={{ marginBottom: 6 }}>
            {STR.story.totalScore} · {data.total_score}/{maxScore}
          </div>
          <ScoreBar score={pct} />
        </div>
        <span className={"sf-badge " + readiness.variant}>{readiness.label}</span>
      </div>

      {dims.length > 0 && (
        <div style={{ marginBottom: 14 }}>
          <div className="sf-micro" style={{ marginBottom: 6 }}>{STR.story.dimensions}</div>
          {dims.map(([name, d]) => (
            <div key={name} className="sf-dim-row">
              <span className="sf-mono" style={{ fontSize: 12 }}>{name}</span>
              <span className="sf-sub" style={{ flex: 1, fontSize: 12.5, textAlign: "right" }}>{(d && d.comment) || ""}</span>
              <ScoreDots score={(d && d.score) || 0} />
            </div>
          ))}
        </div>
      )}

      {(data.blocking_issues || []).length > 0 && (
        <div style={{ marginBottom: 12 }}>
          <div className="sf-micro" style={{ marginBottom: 6 }}>{STR.story.blockingIssues}</div>
          {data.blocking_issues.map((issue, i) => (
            <div key={i} className="sf-issue block"><Icon name="alert-triangle" /><span>{issue}</span></div>
          ))}
        </div>
      )}

      {(data.recommended_additions || []).length > 0 && (
        <div style={{ marginBottom: 12 }}>
          <div className="sf-micro" style={{ marginBottom: 6 }}>{STR.story.recommendedAdditions}</div>
          {data.recommended_additions.map((rec, i) => (
            <div key={i} className="sf-issue rec"><Icon name="notebook" /><span>{rec}</span></div>
          ))}
        </div>
      )}

      {data.rewritten_goal && (
        <div className="sf-card" style={{ background: "var(--accent-dim)", borderColor: "var(--accent-border)" }}>
          <div className="sf-micro" style={{ marginBottom: 6, color: "var(--accent-bright)" }}>{STR.story.rewrittenGoal}</div>
          <div style={{ fontSize: 13.5, lineHeight: 1.55 }}>{data.rewritten_goal}</div>
        </div>
      )}
    </div>
  );
}

const RISK_BADGE = {
  critical: "bad",
  high: "bad",
  medium: "warn",
  low: "dim",
};

// EdgeCasesOutputView: risk-colored table of the edge-case catalog. Raw JSON
// behind the toggle.
function EdgeCasesOutputView({ output }) {
  const [raw, setRaw] = useState(false);
  const cases = Array.isArray(output) ? output : [];

  if (raw || !cases.length) {
    return (
      <div>
        <ViewToggle raw={raw} setRaw={setRaw} richLabel={STR.story.viewPanel} rawLabel={STR.story.viewJSON} />
        <RawBlock>{JSON.stringify(output, null, 2)}</RawBlock>
      </div>
    );
  }

  const cols = STR.story.edgeCols;
  return (
    <div>
      <ViewToggle raw={raw} setRaw={setRaw} richLabel={STR.story.viewPanel} rawLabel={STR.story.viewJSON} />
      <div style={{ maxHeight: 480, overflow: "auto" }}>
        <table className="sf-table">
          <thead>
            <tr>
              <th>{cols.id}</th><th>{cols.category}</th><th>{cols.description}</th>
              <th>{cols.expected}</th><th>{cols.risk}</th><th>{cols.testType}</th>
            </tr>
          </thead>
          <tbody>
            {cases.map((c, i) => (
              <tr key={c.id || i} style={{ cursor: "default" }}>
                <td className="sf-mono" style={{ fontSize: 12 }}>{c.id}</td>
                <td><span className="sf-badge outline">{c.category}</span></td>
                <td style={{ fontSize: 13, lineHeight: 1.45 }}>{c.description}</td>
                <td className="sf-sub" style={{ fontSize: 12.5 }}>{c.expected}</td>
                <td><span className={"sf-badge " + (RISK_BADGE[c.risk] || "dim")}>{c.risk}</span></td>
                <td><span className="sf-chip" style={{ cursor: "default" }}>{c.test_type}</span></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

// OutputView picks the renderer for one mode's persisted output.
function OutputView({ mode, output }) {
  if (mode === "validate") return <ValidateOutputView output={output.output_json} />;
  if (mode === "edge_cases") return <EdgeCasesOutputView output={output.output_json} />;
  return <MarkdownOutput text={output.output_text || ""} />;
}

// TechnicalCard renders the story's "tecnica" extraction (Phase E) — hidden
// entirely when no technical info was extracted.
function TechnicalCard({ technical }) {
  const tec = technical || {};
  const rows = [
    { label: "Componentes afectados", items: tec.componentes_afectados },
    { label: "Entidades de datos", items: tec.entidades_datos },
    { label: "Dependencias técnicas", items: tec.dependencias_tecnicas },
  ].filter((r) => r.items && r.items.length);
  if (!tec.notas_tecnicas && !rows.length) return null;

  return (
    <div className="sf-card" style={{ marginTop: 16 }}>
      <div className="sf-micro" style={{ marginBottom: 12 }}>{STR.story.technical}</div>
      {tec.notas_tecnicas && (
        <div className="sf-sub" style={{ marginBottom: rows.length ? 12 : 0 }}>{tec.notas_tecnicas}</div>
      )}
      {rows.map((r) => (
        <div key={r.label} style={{ marginBottom: 10 }}>
          <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 6 }}>{r.label}</div>
          <div className="sf-chips">
            {r.items.map((item) => <span key={item} className="sf-chip">{item}</span>)}
          </div>
        </div>
      ))}
    </div>
  );
}

function ModeCard({ storyId, mode, output, onRan }) {
  const [loading, setLoading] = useState(false);
  const [waiting, setWaiting] = useState(null);
  const [error, setError] = useState("");

  const run = async (force) => {
    setLoading(true);
    setError("");
    try {
      const res = await fetch(`/api/review/stories/${encodeURIComponent(storyId)}/run`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ mode, force: !!force }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "No se pudo ejecutar.");
      if (!data.ready) {
        setWaiting({ prompt_path: data.prompt_path, result_path: data.result_path });
      } else {
        setWaiting(null);
        onRan();
      }
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="sf-card">
      {error && (
        <div className="sf-error" style={{ marginBottom: 12 }}>
          <Icon name="alert-triangle" /><span>{error}</span>
        </div>
      )}

      {!output && !waiting && (
        <button className="sf-btn primary" disabled={loading} onClick={() => run(false)}>
          <Icon name="player-play" /> {loading ? STR.story.generating : STR.story.generate}
        </button>
      )}

      {waiting && (
        <PromptHandoff
          title={STR.story.waitingResult}
          promptUrl={`/api/review/stories/${encodeURIComponent(storyId)}/prompt?mode=${encodeURIComponent(mode)}`}
          resultPath={waiting.result_path}
          wrapperPrompt={buildAgentPrompt(waiting.prompt_path, waiting.result_path)}
          onResultReady={() => run(false)}
        />
      )}

      {output && (
        <div>
          <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 8 }}>
            <span className="sf-badge ok">v{output.version}</span>
            <span className="sf-h2">{STR.story.result}</span>
          </div>
          <OutputView mode={mode} output={output} />
          {output.vault_note_path && (
            <div style={{ marginTop: 12 }}>
              <div className="sf-micro" style={{ marginBottom: 4 }}>
                <Icon name="notebook" /> {STR.story.savedToVault}
              </div>
              <div className="sf-codeblock">{output.vault_note_path}</div>
            </div>
          )}
          <button className="sf-btn" disabled={loading} onClick={() => run(true)} style={{ marginTop: 12 }}>
            <Icon name="refresh" /> {loading ? STR.story.regenerating : STR.story.regenerate}
          </button>
        </div>
      )}
    </div>
  );
}

export function StoryDetailPage({ storyId, onBack, onOpenStory }) {
  const url = `/api/review/stories/${encodeURIComponent(storyId)}`;
  const { data: story, error, reload } = useJSON(url);
  const [activeMode, setActiveMode] = useState("validate");

  // Esc navigates back to the board (fableplan Phase F3) — skipped while an
  // input/textarea has focus so it never eats form editing.
  useEffect(() => {
    const onKey = (e) => {
      const tag = (e.target.tagName || "").toLowerCase();
      if (e.key === "Escape" && tag !== "input" && tag !== "textarea" && tag !== "select") onBack();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onBack]);

  const onRan = () => {
    invalidate(url);
    invalidate("/api/review/stories", { prefix: true });
    reload();
  };

  if (error) {
    return (
      <div className="sf-page">
        <div className="sf-error"><Icon name="alert-triangle" /><span>{error}</span></div>
      </div>
    );
  }
  if (!story) {
    return (
      <div className="sf-page">
        <SkeletonCard lines={4} />
      </div>
    );
  }

  const st = STORY_STATUS[story.status] || { label: story.status, variant: "dim" };
  const pr = PRIORITY[story.priority];
  const deps = story.dependencies || [];

  return (
    <div className="sf-page">
      <div className="sf-pagehead">
        <div>
          <button className="sf-btn" onClick={onBack} style={{ marginBottom: 12 }} title="Esc">
            <Icon name="arrow-left" /> {STR.story.back}
          </button>
          <div className="sf-h1">
            {story.hu_id} <span className={"sf-badge " + st.variant} style={{ marginLeft: 8 }}>{st.label}</span>
            {pr && <span className={"sf-badge " + pr.variant} style={{ marginLeft: 6 }}>{pr.label}</span>}
            {story.estimate && <span className="sf-badge outline" style={{ marginLeft: 6 }}>{story.estimate}</span>}
          </div>
          <div className="sf-sub">Como {story.persona}, quiero {story.goal}, para {story.value}.</div>
          {deps.length > 0 && (
            <div className="sf-chips" style={{ marginTop: 10, alignItems: "center" }}>
              <span className="sf-micro">{STR.story.dependsOn}</span>
              {deps.map((dep) => (
                <span
                  key={dep}
                  className="sf-chip"
                  style={{ cursor: "pointer" }}
                  title={STR.story.openDep(dep)}
                  onClick={() => onOpenStory && onOpenStory(story.platform + "_" + dep)}
                >
                  {dep}
                </span>
              ))}
            </div>
          )}
        </div>
      </div>

      <div style={{ display: "grid", gridTemplateColumns: "1.3fr 1fr", gap: 16, alignItems: "start" }}>
        <div>
          <div className="sf-tabs" style={{ marginBottom: 16 }}>
            {REVIEW_MODES.map((m) => (
              <button
                key={m.id}
                className={"sf-tab" + (activeMode === m.id ? " on" : "")}
                onClick={() => setActiveMode(m.id)}
              >
                {m.label}
                {story.outputs[m.id] && <span className="count">✓</span>}
              </button>
            ))}
          </div>

          <ModeCard
            key={story.id + ":" + activeMode}
            storyId={story.id}
            mode={activeMode}
            output={story.outputs[activeMode]}
            onRan={onRan}
          />
        </div>

        <div>
          <div className="sf-card">
            <div className="sf-micro" style={{ marginBottom: 12 }}>{STR.story.storyCard}</div>
            <div style={{ fontSize: 13.5, marginBottom: 8 }}><strong>{STR.story.criteria}</strong></div>
            <div className="sf-sub" style={{ whiteSpace: "pre-wrap", marginBottom: 12 }}>{story.criteria || "—"}</div>
            <div style={{ fontSize: 13.5, marginBottom: 4 }}><strong>{STR.story.vaultNote}</strong></div>
            <code className="sf-mono">{story.source_note_path}</code>
          </div>
          <TechnicalCard technical={story.technical} />
        </div>
      </div>
    </div>
  );
}
