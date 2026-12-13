import { useCallback, useEffect, useState } from "react";
import { getFilms, isMock } from "../api";
import type { FilmsResponse } from "../api";
import { errorText } from "../format";
import type { Conversation } from "../useConversation";
import { AnswerCard } from "../components/AnswerCard";
import { AskForm } from "../components/AskForm";
import { FilmsPanel } from "../components/FilmsPanel";
import { History } from "../components/History";
import { UserSelect } from "../components/UserSelect";

interface Props {
  conversation: Conversation;
}

/**
 * Прежний экран: вопрос, карточка ответа и история на одной странице. Остаётся
 * маршрутом /chat — по нему удобно сравнивать с панелью на сайте.
 */
export function ChatPage({ conversation }: Props) {
  const { view, asking, replying, pending } = conversation;
  const [films, setFilms] = useState<FilmsResponse | null>(null);
  const [filmsLoading, setFilmsLoading] = useState(false);
  const [filmsError, setFilmsError] = useState("");

  const loadFilms = useCallback(async () => {
    setFilmsLoading(true);
    try {
      setFilms(await getFilms(conversation.userId));
      setFilmsError("");
    } catch (error: unknown) {
      setFilms(null);
      setFilmsError(errorText(error));
    } finally {
      setFilmsLoading(false);
    }
  }, [conversation.userId]);

  useEffect(() => {
    void loadFilms();
  }, [loadFilms]);

  return (
    <div className="app">
      <main className="main">
        <header className="head">
          <h1>safe-text2sql</h1>
          <UserSelect
            value={conversation.userId}
            options={conversation.userIds}
            onChange={conversation.setUserId}
          />
          {isMock && <span className="tag">mock</span>}
        </header>

        {conversation.usersError !== "" && (
          <p className="error">ошибка загрузки пользователей: {conversation.usersError}</p>
        )}

        <section className="ask" aria-labelledby="ask-title">
          <h2 id="ask-title">вопрос</h2>
          <AskForm disabled={asking} onAsk={(question) => void conversation.ask(question)} />

          <div className="answers">
            {view === null && <p className="muted">задайте вопрос или выберите прогон в истории</p>}
            {view !== null && (
              <AnswerCard
                question={view.question}
                events={view.events}
                response={view.response}
                error={view.error}
                interaction={pending}
                replying={replying}
                onReply={conversation.reply}
              />
            )}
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
