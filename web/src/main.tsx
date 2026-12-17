import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { MockupApp } from "./mockup/MockupApp";
import "./fonts.css";
import "./theme.css";
import "./styles.css";
import "./site/site.css";

const container = document.getElementById("root");

if (container === null) {
  throw new Error("не найден #root");
}

// макет вёрстки: статические данные, сервер не нужен
const mockup = new URLSearchParams(window.location.search).has("mockup");

createRoot(container).render(
  <StrictMode>
    <ErrorBoundary>{mockup ? <MockupApp /> : <App />}</ErrorBoundary>
  </StrictMode>,
);
