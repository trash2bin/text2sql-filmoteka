import type { AuditEntry } from "../api";
import { clock, layerWord, rowsWord } from "../format";
import { Badge } from "./Badge";

interface Props {
  entries: AuditEntry[];
  error: string;
  selected: number | null;
  onSelect: (auditId: number) => void;
}

export function History({ entries, error, selected, onSelect }: Props) {
  return (
    <aside className="audit" aria-labelledby="history-title">
      <div className="section-head">
        <h2 id="history-title">история</h2>
        <span className="count">{entries.length}</span>
      </div>

      {error !== "" && <p className="error">ошибка: {error}</p>}
      {error === "" && entries.length === 0 && <p className="muted">прогонов пока нет</p>}

      <ul className="audit-list">
        {entries.map((entry) => (
          <li
            className={entry.audit_id === selected ? "audit-item audit-item-active" : "audit-item"}
            key={entry.audit_id}
          >
            <button type="button" className="audit-button" onClick={() => onSelect(entry.audit_id)}>
              <span className="audit-top">
                <time className="clock" dateTime={entry.created_at}>
                  {clock(entry.created_at)}
                </time>
                <Badge decision={entry.decision} />
                {entry.refusal_layer !== "" && <span className="layer">{layerWord(entry.refusal_layer)}</span>}
                <span className="audit-nums">
                  {entry.row_count} {rowsWord(entry.row_count)} · {entry.duration_ms} мс
                </span>
              </span>
              <span className="audit-question">{entry.question}</span>
              {entry.reason !== "" && (
                <span className="audit-reason" title={entry.reason}>
                  {entry.reason}
                </span>
              )}
            </button>
          </li>
        ))}
      </ul>
    </aside>
  );
}
