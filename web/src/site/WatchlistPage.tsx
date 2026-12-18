import { useEffect, useState } from "react";
import { getWatchlist } from "../api";
import type { WatchItem } from "../api";
import { errorText, statusWord } from "../format";
import { linkProps } from "../router";

export function WatchlistPage() {
  const [items, setItems] = useState<WatchItem[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    setError("");
    setItems(null);
    getWatchlist()
      .then((loaded) => {
        if (alive) {
          setItems(loaded);
        }
      })
      .catch((problem: unknown) => {
        if (alive) {
          setItems(null);
          setError(errorText(problem));
        }
      });
    return () => {
      alive = false;
    };
  }, []);

  return (
    <>
      <h2 className="page-title">список просмотра</h2>

      {error !== "" && <p className="error">{error}</p>}
      {error === "" && items === null && <p className="muted">загружаем список</p>}
      {items !== null && items.length === 0 && <p className="muted">список пуст</p>}

      {items !== null && items.length > 0 && (
        <div className="watch">
          <div className="watch-head">
            <span>фильм</span>
            <span>владелец</span>
            <span>состояние</span>
            <span>дата</span>
          </div>
          {items.map((item) => (
            <div className="watch-row" key={`${item.user}-${item.film_id}`}>
              <a className="cell-title" {...linkProps(`/films/${item.film_id}`)}>
                {item.title}
              </a>
              <span className="watch-user">{item.user}</span>
              <span className="watch-status">{statusWord(item.status)}</span>
              <span className="cell-year">{item.added_at}</span>
            </div>
          ))}
        </div>
      )}
    </>
  );
}
