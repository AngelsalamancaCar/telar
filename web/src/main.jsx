import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { NavBtn, ToastProvider } from "./components.jsx";
import { STR } from "./strings.js";
import { IngestPage } from "./pages/ingest.jsx";
import { PipelinePage } from "./pages/pipeline.jsx";
import { StoryDetailPage } from "./pages/story.jsx";
import { LibraryPage } from "./pages/library.jsx";

// Hand-rolled hash router (fableplan Phase F3): #/ingest, #/pipeline,
// #/story/<id>, #/library — reload and back/forward keep the location
// instead of dumping the user back to Ingesta. No router dependency.
function parseHash() {
  const h = (window.location.hash || "").replace(/^#\/?/, "");
  const [page, ...rest] = h.split("/");
  if (page === "story" && rest.length) {
    return { page: "story", storyId: decodeURIComponent(rest.join("/")) };
  }
  if (page === "pipeline" || page === "library" || page === "ingest") {
    return { page, storyId: null };
  }
  return { page: "ingest", storyId: null };
}

function App() {
  const [route, setRoute] = useState(parseHash);

  useEffect(() => {
    const onHash = () => setRoute(parseHash());
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  const navigate = (page, storyId = null) => {
    const hash = storyId ? `#/story/${encodeURIComponent(storyId)}` : `#/${page}`;
    if (window.location.hash !== hash) {
      window.location.hash = hash; // hashchange listener updates route
    } else {
      setRoute({ page, storyId });
    }
  };

  const openStory = (id) => navigate("story", id);
  const goPipeline = () => navigate("pipeline");
  const { page, storyId } = route;

  return (
    <div className="sf-shell">
      <aside className="sf-sidebar">
        <div className="sf-logo">
          <div className="sf-logo-mark"><span></span></div>
          <span className="sf-logo-name">Tel<em>ar</em></span>
        </div>
        <nav className="sf-nav">
          <NavBtn icon="file-upload" label={STR.nav.ingest} active={page === "ingest"} onClick={() => navigate("ingest")} />
          <NavBtn icon="layout-kanban" label={STR.nav.pipeline} active={page === "pipeline" || page === "story"} onClick={goPipeline} />
          <NavBtn icon="books" label={STR.nav.library} active={page === "library"} onClick={() => navigate("library")} />
        </nav>
        <div className="sf-nav-spacer"></div>
      </aside>
      <main className="sf-main">
        {page === "ingest" && <IngestPage />}
        {page === "pipeline" && <PipelinePage onOpenStory={openStory} />}
        {page === "story" && <StoryDetailPage storyId={storyId} onBack={goPipeline} onOpenStory={openStory} />}
        {page === "library" && <LibraryPage onOpenStory={openStory} />}
      </main>
    </div>
  );
}

createRoot(document.getElementById("root")).render(
  <ToastProvider>
    <App />
  </ToastProvider>
);
