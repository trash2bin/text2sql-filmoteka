import { useEffect, useState } from "react";
import type { MouseEvent } from "react";

export type Route =
  | { name: "catalog" }
  | { name: "film"; id: number }
  | { name: "collections" }
  | { name: "watchlist" }
  | { name: "chat" };

/**
 * Маршруты и один сохранённый: разбор адреса дешевле библиотеки роутера, а
 * сервер и так отдаёт страницу на любой путь без точки.
 */
export function parseRoute(pathname: string): Route {
  const clean = pathname.replace(/\/+$/, "");
  if (clean === "" || clean === "/") {
    return { name: "catalog" };
  }
  if (clean === "/collections") {
    return { name: "collections" };
  }
  if (clean === "/watchlist") {
    return { name: "watchlist" };
  }
  if (clean === "/chat") {
    return { name: "chat" };
  }
  const film = /^\/films\/(\d+)$/.exec(clean);
  if (film !== null) {
    const id = Number(film[1]);
    if (id > 0) {
      return { name: "film", id };
    }
  }
  return { name: "catalog" };
}

export function navigate(path: string): void {
  if (path === window.location.pathname) {
    return;
  }
  window.history.pushState(null, "", path);
  window.dispatchEvent(new PopStateEvent("popstate"));
}

export function useRoute(): Route {
  const [route, setRoute] = useState<Route>(() => parseRoute(window.location.pathname));
  useEffect(() => {
    const update = () => setRoute(parseRoute(window.location.pathname));
    window.addEventListener("popstate", update);
    return () => window.removeEventListener("popstate", update);
  }, []);
  return route;
}

/** Ссылка внутри сайта: обычный клик идёт через history, средняя кнопка и Ctrl — как всегда. */
export function linkProps(path: string) {
  return {
    href: path,
    onClick: (event: MouseEvent<HTMLAnchorElement>) => {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      ) {
        return;
      }
      event.preventDefault();
      navigate(path);
    },
  };
}
