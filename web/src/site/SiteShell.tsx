import { isMock } from "../api";
import { linkProps } from "../router";
import { ThemeToggle } from "./ThemeToggle";

interface Props {
  current: "catalog" | "collections" | "watchlist" | "chat";
  panelOpen?: boolean;
  onTogglePanel?: () => void;
  /** на странице чата панель не нужна: там тот же разговор во всю ширину */
  assistant?: boolean;
}

export function SiteShell({
  current,
  panelOpen = false,
  onTogglePanel,
  assistant = true,
}: Props) {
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
        <a aria-current={current === "watchlist" ? "page" : undefined} {...linkProps("/watchlist")}>
          список
        </a>
        <a aria-current={current === "chat" ? "page" : undefined} {...linkProps("/chat")}>
          чат
        </a>
      </nav>
      <div className="site-right">
        {isMock && <span className="tag">mock</span>}
        <ThemeToggle />
        {assistant && (
          <button type="button" className="ghost" aria-pressed={panelOpen} onClick={onTogglePanel}>
            ассистент
          </button>
        )}
      </div>
    </header>
  );
}
