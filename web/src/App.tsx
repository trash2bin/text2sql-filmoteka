import { useCallback, useState } from "react";
import { useRoute } from "./router";
import { useConversation } from "./useConversation";
import { ChatPage } from "./pages/ChatPage";
import { AssistantPanel } from "./site/AssistantPanel";
import { CatalogPage } from "./site/CatalogPage";
import { CollectionsPage } from "./site/CollectionsPage";
import { FilmPage } from "./site/FilmPage";
import { SiteShell } from "./site/SiteShell";
import { WatchlistPage } from "./site/WatchlistPage";

export default function App() {
  const route = useRoute();
  const [panelOpen, setPanelOpen] = useState(false);
  const conversation = useConversation(route.name === "chat" || panelOpen);
  const closePanel = useCallback(() => setPanelOpen(false), []);

  if (route.name === "chat") {
    return <ChatPage conversation={conversation} />;
  }

  const current =
    route.name === "collections"
      ? "collections"
      : route.name === "watchlist"
        ? "watchlist"
        : "catalog";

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
          {route.name === "watchlist" && <WatchlistPage />}
        </main>

        <AssistantPanel
          conversation={conversation}
          open={panelOpen}
          onClose={closePanel}
        />
      </div>
    </div>
  );
}
