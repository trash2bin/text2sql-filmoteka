import { useCallback, useEffect, useRef, useState } from "react";
import { ask, getAudit, getRun, getUsers, reply } from "./api";
import type { AskResponse, AuditEntry, Interaction, ReplyPayload, StreamEvent } from "./api";
import { errorText } from "./format";

const HISTORY_LIMIT = 50;
const HISTORY_INTERVAL_MS = 3000;
const NO_STREAM = -1;

export interface RunView {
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

/**
 * Состояние разговора: пользователи, текущий прогон, история. Вынесено из страницы,
 * потому что панель и полная страница чата показывают одно и то же.
 *
 * fixedUserId задаёт сайт: на витрине роль одна, а список ролей остаётся
 * лабораторным инструментом страницы чата.
 */
export function useConversation(fixedUserId?: number) {
  const [userIds, setUserIds] = useState<number[]>([]);
  const [userId, setUserId] = useState(fixedUserId ?? 1);
  const [usersError, setUsersError] = useState("");
  const [view, setView] = useState<RunView | null>(null);
  const [asking, setAsking] = useState(false);
  const [replying, setReplying] = useState(false);
  const [history, setHistory] = useState<AuditEntry[]>([]);
  const [historyError, setHistoryError] = useState("");

  const nextStream = useRef(1);
  const activeStream = useRef(NO_STREAM);

  useEffect(() => {
    if (fixedUserId !== undefined) {
      return;
    }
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
  }, [fixedUserId]);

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

  const patch = useCallback((stream: number, change: (view: RunView) => RunView) => {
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

  const pending = view === null || !view.live ? null : pendingInteraction(view.events);

  return {
    userIds,
    userId,
    setUserId,
    usersError,
    view,
    asking,
    replying,
    history,
    historyError,
    pending,
    ask: handleAsk,
    reply: (payload: ReplyPayload) => {
      if (view !== null && view.sessionId !== null) {
        void handleReply(view.stream, view.sessionId, payload);
      }
    },
    select: (auditId: number) => void handleSelect(auditId),
    refresh: () => void refreshHistory(),
  };
}

export type Conversation = ReturnType<typeof useConversation>;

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
