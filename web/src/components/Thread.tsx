import type { Interaction, ReplyPayload } from "../api";
import type { RunView } from "../useConversation";
import { AnswerCard } from "./AnswerCard";

interface Props {
  turns: RunView[];
  pending: Interaction | null;
  replying: boolean;
  onReply: (payload: ReplyPayload) => void;
}

/**
 * Лента разговора: реплики идут в порядке поступления, вопрос модели ждёт ответа
 * только в последней. Новые ходы добавляются вниз, как в переписке.
 */
export function Thread({ turns, pending, replying, onReply }: Props) {
  return (
    <>
      {turns.map((turn, index) => (
        <AnswerCard
          key={turn.stream}
          question={turn.question}
          events={turn.events}
          response={turn.response}
          error={turn.error}
          interaction={index === turns.length - 1 ? pending : null}
          replying={replying}
          onReply={onReply}
        />
      ))}
    </>
  );
}
