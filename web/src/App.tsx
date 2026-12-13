import { useState } from "react";
import { useRoute } from "./router";
import { useConversation } from "./useConversation";
import { ChatPage } from "./pages/ChatPage";
import { AssistantPanel } from "./site/AssistantPanel";
import { CatalogPage } from "./site/CatalogPage";
import { CollectionsPage } from "./site/CollectionsPage";
import { FilmPage } from "./site/FilmPage";
import { SiteShell } from "./site/SiteShell";

export default function App() {
  const route = useRoute();
  const conversation = useConversation();
  const [panelOpen, setPanelOpen] = useState(false);

  if (route.name === "chat") {
    return <ChatPage conversation={conversation} />;
  }

  const current = route.name === "collections" ? "collections" : "catalog";

  return (
    <div className="site">
      <SiteShell
        current={current}
        panelOpen={panelOpen}
        onTogglePanel={() => setPanelOpen((open) => !open)}
      />

      <div className="site-body" data-panel={panelOpen ? "open" : "closed"}>
        <main className="page">
          {route.name === "catalog" && <CatalogPage />}
          {route.name === "film" && <FilmPage filmId={route.id} />}
          {route.name === "collections" && <CollectionsPage />}
        </main>

        <AssistantPanel
          conversation={conversation}
          open={panelOpen}
          onClose={() => setPanelOpen(false)}
        />
      </div>

      <button type="button" className="fab" hidden={panelOpen} onClick={() => setPanelOpen(true)}>
        ⟡ спросить
      </button>
    </div>
  );
}
