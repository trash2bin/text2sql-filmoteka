import { useCallback, useEffect, useMemo, useState } from "react";
import { getCatalog } from "../api";
import type { CatalogFilters, CatalogPage, Film } from "../api";
import { errorText, hoursText, ratingText } from "../format";
import { linkProps } from "../router";

type Layout = "grid" | "list";

const LAYOUT_KEY = "filmoteka.layout";
const SEARCH_DELAY_MS = 250;

function readLayout(): Layout {
  try {
    return window.localStorage.getItem(LAYOUT_KEY) === "grid" ? "grid" : "list";
  } catch {
    return "list";
  }
}

export function CatalogPage() {
  const [filters, setFilters] = useState<CatalogFilters>({});
  const [search, setSearch] = useState("");
  const [page, setPage] = useState<CatalogPage | null>(null);
  const [error, setError] = useState("");
  const [layout, setLayout] = useState<Layout>(readLayout);

  useEffect(() => {
    const timer = setTimeout(() => {
      setFilters((current) => {
        if ((current.q ?? "") === search) {
          return current;
        }
        return { ...current, q: search };
      });
    }, SEARCH_DELAY_MS);
    return () => clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    let alive = true;
    setError("");
    getCatalog(filters)
      .then((loaded) => {
        if (alive) {
          setPage(loaded);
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
  }, [filters]);

  const resetFilters = useCallback(() => {
    setSearch("");
    setFilters({});
  }, []);

  const changeLayout = useCallback((next: Layout) => {
    setLayout(next);
    try {
      window.localStorage.setItem(LAYOUT_KEY, next);
    } catch {
      // без хранилища выбор вида живёт до перезагрузки
    }
  }, []);

  const facets = useMemo(
    () => page?.facets ?? { genres: [], countries: [], years: [] },
    [page],
  );

  const films = error === "" ? (page?.films ?? []) : [];

  return (
    <>
      <div className="catalog-top">
        {films.length > 0 && (
          <div className="hero">
            <span className="hero-num">{films.length}</span>
            <span className="hero-label">фильмов в выборке</span>
          </div>
        )}
        <div className="seg layout-switch" role="group" aria-label="вид каталога">
          <button
            type="button"
            aria-pressed={layout === "list"}
            onClick={() => changeLayout("list")}
          >
            список
          </button>
          <button
            type="button"
            aria-pressed={layout === "grid"}
            onClick={() => changeLayout("grid")}
          >
            сетка
          </button>
        </div>
      </div>

      <div className="filters">
        <label className="field">
          <span className="field-label">жанр</span>
          <span className="field-select">
            <select
              aria-label="жанр"
              value={filters.genre ?? ""}
              onChange={(event) =>
                setFilters((current) => ({ ...current, genre: event.target.value }))
              }
            >
              <option value="">все</option>
              {facets.genres.map((genre) => (
                <option key={genre} value={genre}>
                  {genre}
                </option>
              ))}
            </select>
          </span>
        </label>
        <label className="field">
          <span className="field-label">страна</span>
          <span className="field-select">
            <select
              aria-label="страна"
              value={filters.country ?? ""}
              onChange={(event) =>
                setFilters((current) => ({ ...current, country: event.target.value }))
              }
            >
              <option value="">все</option>
              {facets.countries.map((country) => (
                <option key={country} value={country}>
                  {country}
                </option>
              ))}
            </select>
          </span>
        </label>
        <label className="field">
          <span className="field-label">год</span>
          <span className="field-select">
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
              <option value="">все</option>
              {facets.years.map((year) => (
                <option key={year} value={year}>
                  {year}
                </option>
              ))}
            </select>
          </span>
        </label>
        <label className="field field-search">
          <span className="field-label">поиск</span>
          <input
            type="text"
            aria-label="поиск по названию"
            placeholder="название"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
        </label>
      </div>

      {error !== "" && <p className="error">каталог недоступен: {error}</p>}
      {error === "" && page === null && <p className="muted">загружаем каталог</p>}

      {error === "" && page !== null && films.length === 0 && (
        <div className="empty">
          <p className="empty-title">ничего не нашлось</p>
          <p className="muted">попробуйте другой жанр, страну или год — или сбросьте фильтры</p>
          <button type="button" onClick={resetFilters}>
            сбросить
          </button>
        </div>
      )}

      {page !== null && films.length > 0 && layout === "grid" && (
        <div className="tiles">
          {films.map((film) => (
            <a key={film.film_id} className="tile" {...linkProps(`/films/${film.film_id}`)}>
              <span className="tile-year">{film.release_year}</span>
              <span className="tile-title">{film.title}</span>
              <span className="tile-tags">{film.genres}</span>
              <span className="tile-meta">
                {hoursText(film.duration_min)} ч ·{" "}
                {film.rating !== undefined && film.rating > 0 ? `${ratingText(film.rating)}/10 · ` : ""}
                {film.age_rating}
              </span>
            </a>
          ))}
        </div>
      )}

      {page !== null && films.length > 0 && layout === "list" && <FilmTable films={films} />}
    </>
  );
}

function FilmTable({ films }: { films: Film[] }) {
  return (
    <div className="rows">
      <div className="rows-head">
        <span>год</span>
        <span>название</span>
        <span className="cell-num">длительность</span>
        <span className="cell-num">оценка</span>
        <span>возраст</span>
        <span>жанры</span>
      </div>
      {films.map((film) => (
        <a key={film.film_id} className="rows-row" {...linkProps(`/films/${film.film_id}`)}>
          <span className="cell-year">{film.release_year}</span>
          <span className="cell-title">{film.title}</span>
          <span className="cell-num">{hoursText(film.duration_min)} ч</span>
          <span className="cell-num">
            {film.rating !== undefined && film.rating > 0 ? ratingText(film.rating) : "—"}
          </span>
          <span className="cell-age">{film.age_rating}</span>
          <span className="cell-genres">{film.genres}</span>
        </a>
      ))}
    </div>
  );
}
