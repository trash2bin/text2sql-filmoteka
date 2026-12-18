import type { AskResponse, Interaction, ReplyPayload, StreamEvent } from "../api";
import { layerWord, rowsWord } from "../format";
import { Badge } from "./Badge";
import { InteractionCard } from "./InteractionCard";
import { Markdown } from "./Markdown";
import { RowsTable } from "./RowsTable";
import { TracePanel, traceSteps } from "./TracePanel";

interface Props {
  question: string;
  events: StreamEvent[];
  response: AskResponse | null;
  error: string;
  interaction: Interaction | null;
  onReply: (payload: ReplyPayload) => void;
  replying: boolean;
}

/**
 * Один ход разговора: вопрос, итог и служебные подробности. Пока прогон идёт,
 * шаги видны по мере поступления; после ответа они убираются под раскрытие,
 * чтобы лента читалась сверху вниз как переписка.
 */
export function AnswerCard({
  question,
  events,
  response,
  error,
  interaction,
  onReply,
  replying,
}: Props) {
  const allowed = response?.decision === "allowed";
  const refused = response?.decision === "refused";
  const steps = traceSteps(events, response?.text ?? "").length;

  return (
    <div className="answer">
      <p className="answer-question">{question}</p>
      <article className="card">
        <div className="card-top">
          {response !== null ? <Badge decision={response.decision} /> : <span className="tag">идёт</span>}
          {response !== null && response.refusal_layer !== "" && (
            <span className="layer">{layerWord(response.refusal_layer)}</span>
          )}
          {response?.truncated === true && <span className="flag">ответ обрезан</span>}
        </div>

        {interaction !== null && (
          <InteractionCard interaction={interaction} disabled={replying} onSubmit={onReply} />
        )}

        {error !== "" && <p className="error">ошибка: {error}</p>}

        {response !== null && response.text !== "" && (
          <div className="answer-text">
            <Markdown text={response.text} />
          </div>
        )}

        {response !== null && allowed && (
          <details className="details">
            <summary>
              данные · {response.row_count} {rowsWord(response.row_count)}
            </summary>
            <RowsTable columns={response.columns} rows={response.rows} />
          </details>
        )}

        {response !== null && refused && (
          <p className="reason">запрос отклонён, подробности в журнале</p>
        )}

        {response === null && events.length > 0 && (
          <div className="live">
            <TracePanel events={events} />
          </div>
        )}

        {response !== null && steps > 0 && (
          <details className="details">
            <summary>ход прогона · {steps}</summary>
            <TracePanel events={events} answerText={response.text} />
          </details>
        )}

        {response !== null && (
          <p className="meta">
            {allowed && (
              <>
                {response.row_count} {rowsWord(response.row_count)} ·{" "}
              </>
            )}
            {response.duration_ms} мс{" · "}
            <span className="audit-ref">audit #{response.audit_id}</span>
          </p>
        )}
      </article>
    </div>
  );
}
