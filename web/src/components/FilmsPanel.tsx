import type { FilmsResponse } from "../api";
import { rowsWord } from "../format";
import { RowsTable } from "./RowsTable";

interface Props {
  films: FilmsResponse | null;
  loading: boolean;
  error: string;
  onReload: () => void;
}

export function FilmsPanel({ films, loading, error, onReload }: Props) {
  return (
    <section className="films">
      <div className="section-head">
        <h2>Фильмы</h2>
        <button type="button" onClick={onReload} disabled={loading}>
          {loading ? "загружаю…" : "обновить"}
        </button>
      </div>
      <p className="note">это ответ БД напрямую, без модели</p>

      {error !== "" && <p className="error">ошибка: {error}</p>}
      {error === "" && films === null && <p className="muted">нет данных</p>}
      {error === "" && films !== null && (
        <>
          <RowsTable columns={films.columns} rows={films.rows} />
          <p className="meta">
            {films.row_count} {rowsWord(films.row_count)} · {films.duration_ms} мс
          </p>
        </>
      )}
    </section>
  );
}
