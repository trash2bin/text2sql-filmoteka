import type { Conversation } from "../useConversation";
import { useStickyThread } from "../useStickyThread";
import { AskForm } from "../components/AskForm";
import { History } from "../components/History";
import { Thread } from "../components/Thread";
import { SiteShell } from "../site/SiteShell";

interface Props {
  conversation: Conversation;
}

/**
 * Страница разговора: та же оболочка и те же реплики, что на сайте, но во всю
 * ширину. Вопрос задаётся снизу, лента прокручивается к последнему ходу, а
 * журнал прогонов стоит сбоку — по нему открывается прошлый ответ.
 */
export function ChatPage({ conversation }: Props) {
  const { view, turns, asking, replying, pending, history, historyError } = conversation;
  const thread = useStickyThread(turns, pending);

  return (
    <div className="site">
      <SiteShell current="chat" assistant={false} />

      <div className="chat-page">
        <main className="chat-main">
          <div className="chat-thread" ref={thread.ref} onScroll={thread.onScroll}>
            {view === null && (
              <p className="chat-empty">
                спросите про фильмы: ответ придёт из витрины, а ход прогона можно раскрыть
                под ответом
              </p>
            )}
            <Thread
              turns={turns}
              pending={pending}
              replying={replying}
              onReply={conversation.reply}
            />
          </div>

          <div className="chat-composer">
            <AskForm
              disabled={asking}
              onAsk={(question) => void conversation.ask(question)}
            />
            <button type="button" className="ghost" onClick={conversation.newDialog}>
              новый диалог
            </button>
          </div>
        </main>

        <aside className="chat-side">
          <History
            entries={history}
            error={historyError}
            selected={view?.auditId ?? null}
            onSelect={conversation.select}
          />
        </aside>
      </div>
    </div>
  );
}
