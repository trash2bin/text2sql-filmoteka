import { useCallback, useEffect, useState } from "react";
import { getFilms, isMock } from "../api";
import type { FilmsResponse } from "../api";
import { errorText } from "../format";
import type { Conversation } from "../useConversation";
import { AskForm } from "../components/AskForm";
import { FilmsPanel } from "../components/FilmsPanel";
import { History } from "../components/History";
import { Thread } from "../components/Thread";

interface Props {
  conversation: Conversation;
}

/**
 * Прежний экран: вопрос, карточка ответа и история на одной странице. Остаётся
 * маршрутом /chat — по нему удобно сравнивать с панелью на сайте.
 */
export function ChatPage({ conversation }: Props) {
  const { view, turns, asking, replying, pending } = conversation;
  const [films, setFilms] = useState<FilmsResponse | null>(null);
  const [filmsLoading, setFilmsLoading] = useState(false);
  const [filmsError, setFilmsError] = useState("");

  const loadFilms = useCallback(async () => {
    setFilmsLoading(true);
    try {
      setFilms(await getFilms());
      setFilmsError("");
    } catch (error: unknown) {
      setFilms(null);
      setFilmsError(errorText(error));
    } finally {
      setFilmsLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadFilms();
  }, [loadFilms]);

  return (
    <div className="app">
      <main className="main">
        <header className="head">
          <h1>safe-text2sql</h1>
          {isMock && <span className="tag">mock</span>}
        </header>

        <section className="ask" aria-labelledby="ask-title">
          <h2 id="ask-title">вопрос</h2>
          <div className="ask-actions">
            <AskForm disabled={asking} onAsk={(question) => void conversation.ask(question)} />
            <button type="button" className="ghost" onClick={conversation.newDialog}>
              новый диалог
            </button>
          </div>

          <div className="answers">
            {view === null && <p className="muted">задайте вопрос или выберите прогон в истории</p>}
            <Thread
              turns={turns}
              pending={pending}
              replying={replying}
              onReply={conversation.reply}
            />
          </div>
        </section>

        <FilmsPanel
          films={films}
          loading={filmsLoading}
          error={filmsError}
          onReload={() => void loadFilms()}
        />
      </main>

      <History
        entries={conversation.history}
        error={conversation.historyError}
        selected={view?.auditId ?? null}
        onSelect={conversation.select}
      />
    </div>
  );
}
