import type { AskResponse, Interaction, ReplyPayload, StreamEvent } from "../api";
import { rowsWord } from "../format";
import { Badge } from "./Badge";
import { InteractionCard } from "./InteractionCard";
import { Markdown } from "./Markdown";
import { RowsTable } from "./RowsTable";
import { SqlBlock } from "./SqlBlock";
import { TracePanel } from "./TracePanel";

interface Props {
  question: string;
  events: StreamEvent[];
  response: AskResponse | null;
  error: string;
  interaction: Interaction | null;
  onReply: (payload: ReplyPayload) => void;
  replying: boolean;
  /** ход прогона раскрыт сразу: в панели он и есть то, за чем смотрят */
  traceOpen?: boolean;
}

export function AnswerCard({
  question,
  events,
  response,
  error,
  interaction,
  onReply,
  replying,
  traceOpen = false,
}: Props) {
  const allowed = response?.decision === "allowed";
  const refused = response?.decision === "refused";
  const className = response === null ? "card card-live" : refused ? "card card-refused" : "card";

  return (
    <div className="answer">
      <p className="answer-question">{question}</p>
      <article className={className}>
        <div className="card-top">
          {response !== null ? <Badge decision={response.decision} /> : <span className="tag">идёт</span>}
          {response !== null && response.refusal_layer !== "" && (
            <span className="layer">{response.refusal_layer}</span>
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
          <>
            <RowsTable columns={response.columns} rows={response.rows} />
            <SqlBlock sql={response.sql} />
          </>
        )}

        {response !== null && refused && (
          <p className="reason">запрос отклонён, причина в журнале и в ходе прогона</p>
        )}

        {response === null && events.length > 0 && <TracePanel events={events} />}

        {response !== null && events.length > 0 && traceOpen && <TracePanel events={events} />}

        {response !== null && events.length > 0 && !traceOpen && (
          <details className="details">
            <summary>ход прогона: {events.length}</summary>
            <TracePanel events={events} />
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
