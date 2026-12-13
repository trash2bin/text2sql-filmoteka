import { isMock } from "../api";
import { linkProps } from "../router";

interface Props {
  current: "catalog" | "collections" | "chat";
  panelOpen: boolean;
  onTogglePanel: () => void;
}

export function SiteShell({ current, panelOpen, onTogglePanel }: Props) {
  return (
    <header className="site-head">
      <p className="site-logo">фильмотека</p>
      <nav className="site-nav">
        <a aria-current={current === "catalog" ? "page" : undefined} {...linkProps("/")}>
          каталог
        </a>
        <a aria-current={current === "collections" ? "page" : undefined} {...linkProps("/collections")}>
          коллекции
        </a>
        <a aria-current={current === "chat" ? "page" : undefined} {...linkProps("/chat")}>
          чат
        </a>
      </nav>
      <div className="site-right">
        {isMock && <span className="tag">mock</span>}
        <button type="button" className="ghost" aria-pressed={panelOpen} onClick={onTogglePanel}>
          ⟡ ассистент
        </button>
      </div>
    </header>
  );
}
