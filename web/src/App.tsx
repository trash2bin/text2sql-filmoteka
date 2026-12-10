import { useCallback, useEffect, useRef, useState } from "react";
import { ask, getAudit, getFilms, getRun, getUsers, isMock, reply } from "./api";
import type { AskResponse, AuditEntry, FilmsResponse, Interaction, ReplyPayload, StreamEvent } from "./api";
import { errorText } from "./format";
import { AnswerCard } from "./components/AnswerCard";
import { AskForm } from "./components/AskForm";
import { FilmsPanel } from "./components/FilmsPanel";
import { History } from "./components/History";
import { UserSelect } from "./components/UserSelect";

const HISTORY_LIMIT = 50;
const HISTORY_INTERVAL_MS = 3000;
const NO_STREAM = -1;

interface View {
  stream: number;
  userId: number;
  auditId: number | null;
  sessionId: string | null;
  question: string;
  events: StreamEvent[];
  response: AskResponse | null;
  error: string;
  live: boolean;
}

export default function App() {
  const [userIds, setUserIds] = useState<number[]>([]);
  const [userId, setUserId] = useState(1);
  const [usersError, setUsersError] = useState("");
  const [view, setView] = useState<View | null>(null);
  const [asking, setAsking] = useState(false);
  const [replying, setReplying] = useState(false);
  const [films, setFilms] = useState<FilmsResponse | null>(null);
  const [filmsLoading, setFilmsLoading] = useState(false);
  const [filmsError, setFilmsError] = useState("");
  const [history, setHistory] = useState<AuditEntry[]>([]);
  const [historyError, setHistoryError] = useState("");

  const nextStream = useRef(1);
  const activeStream = useRef(NO_STREAM);

  useEffect(() => {
    let alive = true;
    getUsers()
      .then((ids) => {
        if (!alive) {
          return;
        }
        setUserIds(ids);
        setUserId((current) => (ids.includes(current) ? current : (ids[0] ?? current)));
      })
      .catch((error: unknown) => {
        if (alive) {
          setUsersError(errorText(error));
        }
      });
    return () => {
      alive = false;
    };
  }, []);

  const refreshHistory = useCallback(async () => {
    try {
      setHistory(await getAudit(HISTORY_LIMIT, userId));
      setHistoryError("");
    } catch (error: unknown) {
      setHistoryError(errorText(error));
    }
  }, [userId]);

  useEffect(() => {
    void refreshHistory();
    const timer = setInterval(() => {
      void refreshHistory();
    }, HISTORY_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [refreshHistory]);

  useEffect(() => {
    activeStream.current = NO_STREAM;
    setView((current) => (current !== null && current.userId !== userId ? null : current));
  }, [userId]);

  const loadFilms = useCallback(async () => {
    setFilmsLoading(true);
    try {
      setFilms(await getFilms(userId));
      setFilmsError("");
    } catch (error: unknown) {
      setFilms(null);
      setFilmsError(errorText(error));
    } finally {
      setFilmsLoading(false);
    }
  }, [userId]);

  useEffect(() => {
    void loadFilms();
  }, [loadFilms]);

  const patch = useCallback((stream: number, change: (view: View) => View) => {
    setView((current) => {
      if (current === null || current.stream !== stream || activeStream.current !== stream) {
        return current;
      }
      return change(current);
    });
  }, []);

  const handleAsk = useCallback(
    async (question: string) => {
      const stream = nextStream.current;
      nextStream.current += 1;
      activeStream.current = stream;
      setAsking(true);
      setView({
        stream,
        userId,
        auditId: null,
        sessionId: null,
        question,
        events: [],
        response: null,
        error: "",
        live: true,
      });
      try {
        const response = await ask(userId, question, (event) => {
          if (event.kind === "answer" || event.kind === "error") {
            return;
          }
          patch(stream, (current) => ({
            ...current,
            events: [...current.events, event],
            sessionId: event.session_id ?? current.sessionId,
          }));
        });
        patch(stream, (current) => ({ ...current, response, auditId: response.audit_id }));
        void refreshHistory();
      } catch (error: unknown) {
        const message = errorText(error);
        patch(stream, (current) => ({ ...current, error: message }));
      } finally {
        setAsking(false);
      }
    },
    [userId, patch, refreshHistory],
  );

  const handleReply = useCallback(
    async (stream: number, sessionId: string, payload: ReplyPayload) => {
      setReplying(true);
      try {
        await reply(sessionId, payload);
        patch(stream, (current) => ({
          ...current,
          events: [...current.events, { kind: "status", text: "ответ отправлен" }],
        }));
      } catch (error: unknown) {
        patch(stream, (current) => ({ ...current, error: errorText(error) }));
      } finally {
        setReplying(false);
      }
    },
    [patch],
  );

  const handleSelect = useCallback(
    async (auditId: number) => {
      const entry = history.find((candidate) => candidate.audit_id === auditId);
      if (entry === undefined) {
        return;
      }
      activeStream.current = NO_STREAM;
      setView({
        stream: NO_STREAM,
        userId: entry.user_id,
        auditId,
        sessionId: null,
        question: entry.question,
        events: [],
        response: null,
        error: "",
        live: false,
      });
      try {
        const run = await getRun(auditId);
        setView((current) =>
          current === null || current.auditId !== auditId
            ? current
            : { ...current, events: run.events, response: run.answer },
        );
      } catch (error: unknown) {
        const message = errorText(error);
        setView((current) =>
          current === null || current.auditId !== auditId
            ? current
            : { ...current, error: message },
        );
      }
    },
    [history],
  );

  return (
    <div className="app">
      <main className="main">
        <header className="head">
          <h1>safe-text2sql</h1>
          <UserSelect value={userId} options={userIds} onChange={setUserId} />
          {isMock && <span className="tag">mock</span>}
        </header>

        {usersError !== "" && <p className="error">ошибка загрузки пользователей: {usersError}</p>}

        <section className="ask" aria-labelledby="ask-title">
          <h2 id="ask-title">вопрос</h2>
          <AskForm disabled={asking} onAsk={(question) => void handleAsk(question)} />

          <div className="answers">
            {view === null && <p className="muted">задайте вопрос или выберите прогон в истории</p>}
            {view !== null && (
              <AnswerCard
                question={view.question}
                events={view.events}
                response={view.response}
                error={view.error}
                interaction={view.live ? pendingInteraction(view.events) : null}
                replying={replying}
                onReply={(payload) => {
                  if (view.sessionId !== null) {
                    void handleReply(view.stream, view.sessionId, payload);
                  }
                }}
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
        entries={history}
        error={historyError}
        selected={view?.auditId ?? null}
        onSelect={(auditId) => void handleSelect(auditId)}
      />
    </div>
  );
}

/** Последний вопрос модели без ответа: пока он есть, прогон ждёт пользователя. */
function pendingInteraction(events: StreamEvent[]): Interaction | null {
  for (let index = events.length - 1; index >= 0; index -= 1) {
    const event = events[index];
    if (event === undefined) {
      continue;
    }
    if (event.kind === "interaction" && event.interaction !== undefined) {
      const answered = events
        .slice(index + 1)
        .some((next) => next.kind === "tool_result" || next.kind === "text");
      return answered ? null : event.interaction;
    }
  }
  return null;
}
