import { useCallback, useEffect, useMemo, useState } from "react";
import { getCatalog } from "../api";
import type { CatalogFilters, CatalogPage, Film } from "../api";
import { errorText } from "../format";
import { linkProps } from "../router";

type Layout = "grid" | "list";

const LAYOUT_KEY = "filmoteka.layout";

function readLayout(): Layout {
  const stored = window.localStorage.getItem(LAYOUT_KEY);
  return stored === "list" ? "list" : "grid";
}

interface Props {
  userId: number;
}

export function CatalogPage({ userId }: Props) {
  const [filters, setFilters] = useState<CatalogFilters>({});
  const [page, setPage] = useState<CatalogPage | null>(null);
  const [error, setError] = useState("");
  const [layout, setLayout] = useState<Layout>(readLayout);

  useEffect(() => {
    let alive = true;
    setError("");
    getCatalog(userId, filters)
      .then((loaded) => {
        if (alive) {
          setPage(loaded);
        }
      })
      .catch((problem: unknown) => {
        if (alive) {
          setPage(null);
          setError(errorText(problem));
        }
      });
    return () => {
      alive = false;
    };
  }, [userId, filters]);

  const changeLayout = useCallback((next: Layout) => {
    setLayout(next);
    window.localStorage.setItem(LAYOUT_KEY, next);
  }, []);

  const facets = useMemo(
    () => page?.facets ?? { genres: [], countries: [], years: [] },
    [page],
  );

  return (
    <>
      <div className="filters">
        <select
          aria-label="жанр"
          value={filters.genre ?? ""}
          onChange={(event) => setFilters((current) => ({ ...current, genre: event.target.value }))}
        >
          <option value="">жанр: все</option>
          {facets.genres.map((genre) => (
            <option key={genre} value={genre}>
              {genre}
            </option>
          ))}
        </select>
        <select
          aria-label="страна"
          value={filters.country ?? ""}
          onChange={(event) => setFilters((current) => ({ ...current, country: event.target.value }))}
        >
          <option value="">страна: все</option>
          {facets.countries.map((country) => (
            <option key={country} value={country}>
              {country}
            </option>
          ))}
        </select>
        <select
          aria-label="год"
          value={filters.year === undefined ? "" : String(filters.year)}
          onChange={(event) =>
            setFilters((current) => ({
              ...current,
              year: event.target.value === "" ? undefined : Number(event.target.value),
            }))
          }
        >
          <option value="">год: все</option>
          {facets.years.map((year) => (
            <option key={year} value={year}>
              {year}
            </option>
          ))}
        </select>
        <input
          aria-label="поиск по названию"
          placeholder="поиск по названию"
          value={filters.q ?? ""}
          onChange={(event) => setFilters((current) => ({ ...current, q: event.target.value }))}
        />
        <div className="layout-switch">
          <button
            type="button"
            aria-pressed={layout === "grid"}
            onClick={() => changeLayout("grid")}
          >
            сетка
          </button>
          <button
            type="button"
            aria-pressed={layout === "list"}
            onClick={() => changeLayout("list")}
          >
            список
          </button>
        </div>
      </div>

      {error !== "" && <p className="error">каталог недоступен: {error}</p>}
      {error === "" && page === null && <p className="muted">загружаем каталог</p>}
      {page !== null && page.films.length === 0 && <p className="muted">ничего не нашлось</p>}

      {page !== null && layout === "grid" && (
        <div className="tiles">
          {page.films.map((film) => (
            <a key={film.film_id} className="tile" {...linkProps(`/films/${film.film_id}`)}>
              <span className="cover" aria-hidden="true">
                {initials(film.title)}
              </span>
              <span className="tile-title">{film.title}</span>
              <span className="tile-meta">
                {film.release_year} · {film.duration_min} мин · {film.age_rating}
              </span>
              <span className="tile-tags">{film.genres}</span>
            </a>
          ))}
        </div>
      )}

      {page !== null && layout === "list" && <FilmTable films={page.films} />}

      {page !== null && <p className="total">{page.films.length} фильмов</p>}
    </>
  );
}

function FilmTable({ films }: { films: Film[] }) {
  return (
    <div className="rows">
      <div className="rows-head">
        <span>название</span>
        <span>год</span>
        <span>длительность</span>
        <span>жанры</span>
        <span>возраст</span>
      </div>
      {films.map((film) => (
        <a key={film.film_id} className="rows-row" {...linkProps(`/films/${film.film_id}`)}>
          <span>{film.title}</span>
          <span>{film.release_year}</span>
          <span>{film.duration_min} мин</span>
          <span>{film.genres}</span>
          <span>{film.age_rating}</span>
        </a>
      ))}
    </div>
  );
}

export function initials(title: string): string {
  return title
    .split(" ")
    .slice(0, 2)
    .map((word) => word.charAt(0).toUpperCase())
    .join("");
}
