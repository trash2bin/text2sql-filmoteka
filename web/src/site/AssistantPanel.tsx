import { useEffect, useRef } from "react";
import type { Conversation } from "../useConversation";
import { useStickyThread } from "../useStickyThread";
import { AskForm } from "../components/AskForm";
import { History } from "../components/History";
import { Thread } from "../components/Thread";

interface Props {
  conversation: Conversation;
  open: boolean;
  onClose: () => void;
}

/**
 * Выдвижная панель: тот же разговор, что и на странице чата, но поверх сайта.
 * Вопрос задаётся снизу, лента растёт вверх — как в переписке. Глубину разбора
 * объявляет сервер первым кадром, поэтому «админ-режим» здесь — прочитанный флаг.
 */
export function AssistantPanel({ conversation, open, onClose }: Props) {
  const { view, turns, asking, replying, pending } = conversation;
  const admin = view?.events.some((event) => event.kind === "session" && event.admin === true) ?? false;
  const input = useRef<HTMLInputElement | null>(null);
  const thread = useStickyThread(turns, pending, open);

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
        {admin && <span className="pill pill-admin">админ-режим</span>}
        <div className="panel-actions">
          <button type="button" className="ghost" onClick={conversation.newDialog}>
            новый диалог
          </button>
          <button type="button" className="ghost" onClick={onClose}>
            закрыть
          </button>
        </div>
      </div>

      <div className="panel-body" ref={thread.ref} onScroll={thread.onScroll}>
        <details className="details panel-history">
          <summary>история · {conversation.history.length}</summary>
          <History
            entries={conversation.history}
            error={conversation.historyError}
            selected={view?.auditId ?? null}
            onSelect={conversation.select}
          />
        </details>

        {view === null && (
          <p className="muted">спросите про фильмы: ответ придёт из витрины</p>
        )}
        <Thread
          turns={turns}
          pending={pending}
          replying={replying}
          onReply={conversation.reply}
        />
      </div>

      <div className="panel-foot">
        <AskForm
          disabled={asking}
          inputRef={input}
          onAsk={(question) => void conversation.ask(question)}
        />
      </div>
    </aside>
  );
}
