import { useCallback, useEffect, useRef, useState } from "react";
import { ask, getAudit, getDialog, getRun, newDialog, reply } from "./api";
import type { AskResponse, AuditEntry, Interaction, ReplyPayload, StreamEvent } from "./api";
import { errorText } from "./format";

const HISTORY_LIMIT = 50;
const HISTORY_INTERVAL_MS = 3000;
const NO_STREAM = -1;

export interface RunView {
  stream: number;
  auditId: number | null;
  sessionId: string | null;
  question: string;
  events: StreamEvent[];
  response: AskResponse | null;
  error: string;
  live: boolean;
}

/**
 * Состояние разговора: реплики текущего диалога и журнал его прогонов. Вынесено из
 * страницы, потому что панель и полная страница чата показывают одно и то же.
 * Адрес разговора приходит cookie и живёт на сервере, поэтому лента после
 * перезагрузки пуста, а прошлые прогоны находятся в журнале по фильтру диалога.
 * Опрос журнала идёт только пока разговор виден: на странице чата или в открытой панели.
 */
export function useConversation(active = true) {
  const [turns, setTurns] = useState<RunView[]>([]);
  const [dialogId, setDialogId] = useState<string | null>(null);
  const [asking, setAsking] = useState(false);
  const [replying, setReplying] = useState(false);
  const [history, setHistory] = useState<AuditEntry[]>([]);
  const [historyError, setHistoryError] = useState("");

  const nextStream = useRef(1);
  const activeStream = useRef(NO_STREAM);
  const view = turns.length === 0 ? null : (turns[turns.length - 1] ?? null);

  // адрес берётся у сервера: cookie HttpOnly, а до первого вопроса разговора нет
  useEffect(() => {
    let alive = true;
    void getDialog()
      .then((id) => {
        if (alive) {
          // вопрос мог начать разговор раньше ответа на чтение адреса
          setDialogId((current) => current ?? (id === "" ? null : id));
        }
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);

  const refreshHistory = useCallback(async () => {
    if (dialogId === null) {
      setHistory([]);
      return;
    }
    try {
      setHistory(await getAudit(HISTORY_LIMIT, dialogId));
      setHistoryError("");
    } catch (error: unknown) {
      setHistoryError(errorText(error));
    }
  }, [dialogId]);

  useEffect(() => {
    if (!active || dialogId === null) {
      return;
    }
    void refreshHistory();
    const timer = setInterval(() => {
      void refreshHistory();
    }, HISTORY_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [active, dialogId, refreshHistory]);

  const patch = useCallback((stream: number, change: (view: RunView) => RunView) => {
    setTurns((current) =>
      current.map((turn) => (turn.stream === stream && activeStream.current === stream ? change(turn) : turn)),
    );
  }, []);

  const handleAsk = useCallback(
    async (question: string) => {
      const stream = nextStream.current;
      nextStream.current += 1;
      activeStream.current = stream;
      setAsking(true);
      setTurns((current) => [
        ...current,
        {
          stream,
          auditId: null,
          sessionId: null,
          question,
          events: [],
          response: null,
          error: "",
          live: true,
        },
      ]);
      try {
        const response = await ask(question, (event) => {
          if (event.kind === "answer" || event.kind === "error") {
            return;
          }
          patch(stream, (current) => ({
            ...current,
            events: [...current.events, event],
            sessionId: event.session_id ?? current.sessionId,
          }));
        });
        if (activeStream.current !== stream) {
          return;
        }
        patch(stream, (current) => ({ ...current, response, auditId: response.audit_id, live: false }));
        // профиль мог смениться на сервере: тогда пришёл адрес нового разговора
        setDialogId(response.dialog_id === "" ? null : response.dialog_id);
        void refreshHistory();
      } catch (error: unknown) {
        const message = errorText(error);
        patch(stream, (current) => ({ ...current, error: message, live: false }));
      } finally {
        setAsking(false);
      }
    },
    [patch, refreshHistory],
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

  const handleNewDialog = useCallback(async () => {
    activeStream.current = NO_STREAM;
    try {
      const id = await newDialog();
      setDialogId(id === "" ? null : id);
      setTurns([]);
      setHistory([]);
      setHistoryError("");
    } catch (error: unknown) {
      setHistoryError(errorText(error));
    }
  }, []);

  const handleSelect = useCallback(
    async (auditId: number) => {
      const entry = history.find((candidate) => candidate.audit_id === auditId);
      if (entry === undefined) {
        return;
      }
      activeStream.current = NO_STREAM;
      setTurns([
        {
          stream: NO_STREAM,
          auditId,
          sessionId: null,
          question: entry.question,
          events: [],
          response: null,
          error: "",
          live: false,
        },
      ]);
      try {
        const run = await getRun(auditId);
        setTurns((current) =>
          current.length === 0 || current[0]?.auditId !== auditId
            ? current
            : [{ ...current[0], events: run.events, response: run.answer }],
        );
      } catch (error: unknown) {
        const message = errorText(error);
        setTurns((current) =>
          current.length === 0 || current[0]?.auditId !== auditId
            ? current
            : [{ ...current[0], error: message }],
        );
      }
    },
    [history],
  );

  const pending = view === null || !view.live ? null : pendingInteraction(view.events);

  return {
    turns,
    view,
    asking,
    replying,
    history,
    historyError,
    dialogId,
    pending,
    ask: handleAsk,
    newDialog: () => void handleNewDialog(),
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
        .some(
          (next) =>
            next.kind === "tool_result" ||
            next.kind === "tool_started" ||
            next.kind === "tool_args_delta" ||
            next.kind === "tool_finished" ||
            next.kind === "text" ||
            next.kind === "status" ||
            next.kind === "completed" ||
            next.kind === "failed" ||
            next.kind === "cancelled" ||
            next.kind === "superseded" ||
            next.kind === "expired",
        );
      return answered ? null : event.interaction;
    }
  }
  return null;
}
