import { useEffect, useState } from "react";
import { getFilm } from "../api";
import type { FilmCard } from "../api";
import { errorText } from "../format";
import { linkProps } from "../router";

interface Props {
  userId: number;
  filmId: number;
}

export function FilmPage({ userId, filmId }: Props) {
  const [card, setCard] = useState<FilmCard | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    setCard(null);
    setError("");
    getFilm(userId, filmId)
      .then((loaded) => {
        if (alive) {
          setCard(loaded);
        }
      })
      .catch((problem: unknown) => {
        if (alive) {
          setError(errorText(problem));
        }
      });
    return () => {
      alive = false;
    };
  }, [userId, filmId]);

  return (
    <>
      <a className="ghost back" {...linkProps("/")}>
        ← каталог
      </a>

      {error !== "" && <p className="error">карточка недоступна: {error}</p>}
      {error === "" && card === null && <p className="muted">загружаем фильм</p>}

      {card !== null && (
        <>
          <div className="film-head">
            <h2>{card.film.title}</h2>
            <p className="film-meta">
              {card.film.release_year} · {card.film.duration_min} мин · {card.film.age_rating} ·{" "}
              {card.film.genres} · {card.film.countries}
            </p>
          </div>

          {card.film.description !== undefined && card.film.description !== "" && (
            <p className="film-desc">{card.film.description}</p>
          )}

          <dl className="facts">
            <dt>Режиссёр</dt>
            <dd>{card.directors.length > 0 ? card.directors.join(", ") : "не указан"}</dd>
            <dt>В ролях</dt>
            <dd>
              {card.cast.length === 0 && "не указаны"}
              {card.cast.map((person) => (
                <div key={`${person.name}-${person.role ?? ""}`}>
                  {person.name}
                  {person.role !== undefined && person.role !== "" && ` — ${person.role}`}
                </div>
              ))}
            </dd>
          </dl>

          <section className="section">
            <h3>отзывы</h3>
            {card.reviews.length === 0 && <p className="muted">отзывов пока нет</p>}
            {card.reviews.map((review, index) => (
              <div key={`${review.author}-${index}`} className="review">
                <div className="review-head">
                  <span>{review.author}</span>
                  <span className="score">{review.score}/10</span>
                  <span>{review.date}</span>
                </div>
                {review.body}
              </div>
            ))}
          </section>

          <section className="section">
            <h3>коллекции</h3>
            {card.collections.length === 0 && <p className="muted">фильм не входит в коллекции</p>}
            {card.collections.map((collection) => (
              <div key={collection.collection_id} className="collection">
                <span>{collection.title}</span>
                <span className="film-meta">
                  {collection.own ? "своя" : `viewer_${collection.user_id}`} ·{" "}
                  {collection.is_public ? "публичная" : "приватная"}
                </span>
              </div>
            ))}
          </section>
        </>
      )}
    </>
  );
}
