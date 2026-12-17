export type Theme = "dark" | "light";

const STORAGE_KEY = "filmoteka.theme";

/** Тему выставил скрипт в index.html до первой отрисовки: читаем готовое значение. */
export function readTheme(): Theme {
  return document.documentElement.dataset.theme === "light" ? "light" : "dark";
}

export function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme;
  window.localStorage.setItem(STORAGE_KEY, theme);
}
