import { Component } from "react";
import type { ErrorInfo, ReactNode } from "react";

interface Props {
  children: ReactNode;
}

interface State {
  message: string;
}

/** Ловит сбой отрисовки: одна сломанная карточка не должна оставлять пустую страницу. */
export class ErrorBoundary extends Component<Props, State> {
  state: State = { message: "" };

  static getDerivedStateFromError(error: unknown): State {
    return { message: error instanceof Error ? error.message : String(error) };
  }

  componentDidCatch(error: Error, info: ErrorInfo): void {
    console.error("render failed", error, info.componentStack);
  }

  render(): ReactNode {
    if (this.state.message === "") {
      return this.props.children;
    }
    return (
      <div className="app">
        <main className="main">
          <header className="head">
            <h1>safe-text2sql</h1>
          </header>
          <p className="error">интерфейс не смог показать ответ: {this.state.message}</p>
          <button type="button" className="button" onClick={() => window.location.reload()}>
            перезагрузить
          </button>
        </main>
      </div>
    );
  }
}
