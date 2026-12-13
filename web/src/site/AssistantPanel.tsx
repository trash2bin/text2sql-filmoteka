import { useEffect, useRef } from "react";
import type { Conversation } from "../useConversation";
import { AnswerCard } from "../components/AnswerCard";
import { AskForm } from "../components/AskForm";
import { History } from "../components/History";

interface Props {
  conversation: Conversation;
  open: boolean;
  onClose: () => void;
}

/**
 * Выдвижная панель: тот же прогон, что и на странице чата, но поверх сайта.
 * Глубину разбора объявляет сервер первым кадром, поэтому «админ-режим» здесь —
 * это прочитанный флаг, а не переключатель.
 */
export function AssistantPanel({ conversation, open, onClose }: Props) {
  const { view, asking, replying, pending } = conversation;
  const admin = view?.events.some((event) => event.kind === "session" && event.admin === true) ?? false;
  const input = useRef<HTMLInputElement | null>(null);

  // панель открылась — курсор в поле вопроса; Esc закрывает её, как обычный диалог
  useEffect(() => {
    if (!open) {
      return;
    }
    input.current?.focus();
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  return (
    <aside className="panel" hidden={!open} aria-label="ассистент">
      <div className="panel-head">
        <h2>ассистент</h2>
        {admin && <span className="pill pill-ok">админ-режим</span>}
        <div className="panel-actions">
          <button type="button" className="ghost" onClick={onClose}>
            закрыть
          </button>
        </div>
      </div>

      <div className="panel-body">
        <AskForm
          disabled={asking}
          inputRef={input}
          onAsk={(question) => void conversation.ask(question)}
        />

        {view === null && <p className="muted">спросите про фильмы: ответ придёт из витрины</p>}
        {view !== null && (
          <AnswerCard
            question={view.question}
            events={view.events}
            response={view.response}
            error={view.error}
            interaction={pending}
            replying={replying}
            onReply={conversation.reply}
            traceOpen
          />
        )}

        <details className="details panel-history">
          <summary>история: {conversation.history.length}</summary>
          <History
            entries={conversation.history}
            error={conversation.historyError}
            selected={view?.auditId ?? null}
            onSelect={conversation.select}
          />
        </details>
      </div>
    </aside>
  );
}
