import { useEffect, useState } from "react";
import { useRoute } from "./router";
import { useConversation } from "./useConversation";
import { ChatPage } from "./pages/ChatPage";
import { AssistantPanel } from "./site/AssistantPanel";
import { CatalogPage } from "./site/CatalogPage";
import { CollectionsPage } from "./site/CollectionsPage";
import { FilmPage } from "./site/FilmPage";
import { SiteShell } from "./site/SiteShell";

// витрина работает под одной ролью: список ролей — лабораторный инструмент /chat
const DEMO_USER = 1;

export default function App() {
  const route = useRoute();
  const conversation = useConversation(route.name === "chat" ? undefined : DEMO_USER);
  const [panelOpen, setPanelOpen] = useState(false);

  // панель закрывается на смене пользователя: прогон прошлого пользователя в ней
  // больше не к месту
  useEffect(() => {
    setPanelOpen(false);
  }, [conversation.userId]);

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
          {route.name === "catalog" && <CatalogPage userId={conversation.userId} />}
          {route.name === "film" && (
            <FilmPage userId={conversation.userId} filmId={route.id} />
          )}
          {route.name === "collections" && <CollectionsPage userId={conversation.userId} />}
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
