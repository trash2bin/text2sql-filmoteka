import { useState } from "react";
import { applyTheme, readTheme } from "../theme";
import type { Theme } from "../theme";

const labels: Record<Theme, string> = {
  dark: "тёмная",
  light: "светлая",
};

export function ThemeToggle() {
  const [theme, setTheme] = useState<Theme>(readTheme);

  function choose(next: Theme) {
    setTheme(next);
    applyTheme(next);
  }

  return (
    <div className="seg" role="group" aria-label="тема">
      {(Object.keys(labels) as Theme[]).map((value) => (
        <button
          key={value}
          type="button"
          aria-pressed={theme === value}
          onClick={() => choose(value)}
        >
          {labels[value]}
        </button>
      ))}
    </div>
  );
}
