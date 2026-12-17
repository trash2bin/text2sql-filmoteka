import { useState } from "react";
import "../site/site.css";
import { CARD, COLLECTIONS, COUNTRIES, FILMS, GENRES, RUN, YEARS } from "./fixtures";
import type { MockFilm, PanelStep } from "./fixtures";


type Variant = "grid" | "list" | "card";
type View = "catalog" | "collections";

export function MockupApp() {
  const [variant, setVariant] = useState<Variant>("grid");
  const [view, setView] = useState<View>("catalog");
  const [panel, setPanel] = useState(true);
  const [admin, setAdmin] = useState(true);
  const [current, setCurrent] = useState<MockFilm>(CARD.film);

  const openFilm = (film: MockFilm) => {
    setCurrent(film);
    setVariant("card");
  };

  return (
    <div className="mock">
      <div className="mock-bar">
        <strong>макет</strong>
        <span>статические данные, без сервера и модели</span>
        <div className="mock-switch">
          <button type="button" aria-pressed={variant === "grid"} onClick={() => setVariant("grid")}>
            каталог · сетка
          </button>
          <button type="button" aria-pressed={variant === "list"} onClick={() => setVariant("list")}>
            каталог · список
          </button>
          <button type="button" aria-pressed={variant === "card"} onClick={() => setVariant("card")}>
            карточка
          </button>
          <button type="button" aria-pressed={admin} onClick={() => setAdmin((value) => !value)}>
            админ-режим
          </button>
        </div>
      </div>

      <header className="site-head">
        <p className="site-logo">фильмотека</p>
        <nav className="site-nav">
          <a
            href="#catalog"
            aria-current={view === "catalog" ? "page" : undefined}
            onClick={(event) => {
              event.preventDefault();
              setView("catalog");
            }}
          >
            каталог
          </a>
          <a
            href="#collections"
            aria-current={view === "collections" ? "page" : undefined}
            onClick={(event) => {
              event.preventDefault();
              setView("collections");
            }}
          >
            коллекции
          </a>
        </nav>
        <div className="site-right">
          <button type="button" className="ghost" aria-pressed={panel} onClick={() => setPanel((open) => !open)}>
            ассистент
          </button>
        </div>
      </header>

      <div className="site-body" data-panel={panel ? "open" : "closed"}>
        <div className="page">
          {view === "catalog" && variant === "grid" && <CatalogGrid onOpen={openFilm} />}
          {view === "catalog" && variant === "list" && <CatalogList onOpen={openFilm} />}
          {view === "catalog" && variant === "card" && <FilmCard film={current} onBack={() => setVariant("grid")} />}
          {view === "collections" && <Collections />}
        </div>

        <aside className="panel" hidden={!panel} aria-label="ассистент">
          <div className="panel-head">
            <h2>ассистент</h2>
            <span className={admin ? "pill pill-admin" : "pill"}>{admin ? "админ-режим" : "обычный"}</span>
            <button type="button" className="ghost" onClick={() => setPanel(false)}>
              закрыть
            </button>
          </div>
          <div className="panel-body">
            {RUN.map((step, index) => (
              <Step key={index} step={step} admin={admin} />
            ))}
          </div>
          <div className="panel-foot">
            история прогонов и разбор — здесь же; поле вопроса внизу панели
          </div>
        </aside>
      </div>
    </div>
  );
}

function Filters() {
  return (
    <div className="filters">
      <label className="field">
        <span className="field-label">жанр</span>
        <span className="field-select">
          <select defaultValue="">
            <option value="">все</option>
            {GENRES.map((genre) => (
              <option key={genre}>{genre}</option>
            ))}
          </select>
        </span>
      </label>
      <label className="field">
        <span className="field-label">страна</span>
        <span className="field-select">
          <select defaultValue="">
            <option value="">все</option>
            {COUNTRIES.map((country) => (
              <option key={country}>{country}</option>
            ))}
          </select>
        </span>
      </label>
      <label className="field">
        <span className="field-label">год</span>
        <span className="field-select">
          <select defaultValue="">
            <option value="">все</option>
            {YEARS.map((year) => (
              <option key={year}>{year}</option>
            ))}
          </select>
        </span>
      </label>
      <label className="field field-search">
        <span className="field-label">поиск</span>
        <input type="text" placeholder="название" />
      </label>
    </div>
  );
}

function CatalogGrid({ onOpen }: { onOpen: (film: MockFilm) => void }) {
  return (
    <>
      <div className="catalog-top">
        <div className="hero">
          <span className="hero-num">{FILMS.length}</span>
          <span className="hero-label">фильмов в выборке</span>
        </div>
      </div>
      <Filters />
      <div className="tiles">
        {FILMS.map((film) => (
          <button key={film.id} type="button" className="tile" onClick={() => onOpen(film)}>
            <span className="tile-year">{film.year}</span>
            <span className="tile-title">{film.title}</span>
            <span className="tile-tags">{film.genres.join(", ")}</span>
            <span className="tile-meta">
              {film.minutes} мин · {film.age}
            </span>
          </button>
        ))}
      </div>
    </>
  );
}

function CatalogList({ onOpen }: { onOpen: (film: MockFilm) => void }) {
  return (
    <>
      <div className="catalog-top">
        <div className="hero">
          <span className="hero-num">{FILMS.length}</span>
          <span className="hero-label">фильмов в выборке</span>
        </div>
      </div>
      <Filters />
      <div className="rows">
        <div className="rows-head">
          <span>год</span>
          <span>название</span>
          <span className="cell-num">длительность</span>
          <span>возраст</span>
          <span>жанры</span>
        </div>
        {FILMS.map((film) => (
          <div key={film.id} className="rows-row" onClick={() => onOpen(film)}>
            <span className="cell-year">{film.year}</span>
            <span className="cell-title">{film.title}</span>
            <span className="cell-num">{film.minutes} мин</span>
            <span className="cell-age">{film.age}</span>
            <span className="cell-genres">{film.genres.join(", ")}</span>
          </div>
        ))}
      </div>
    </>
  );
}

function FilmCard({ film, onBack }: { film: MockFilm; onBack: () => void }) {
  return (
    <>
      <button type="button" className="back" aria-label="назад в каталог" onClick={onBack}>
        ←
      </button>
      <div className="film-head">
        <h2>{film.title}</h2>
        <p className="film-meta">
          {film.year} · {film.minutes} мин · {film.age} · {film.genres.join(", ")} ·{" "}
          {film.countries.join(", ")}
        </p>
      </div>
      <p className="film-desc">{film.description ?? "Описание в витрине пустое."}</p>

      <dl className="facts">
        <dt>Режиссёр</dt>
        <dd>{CARD.directors.join(", ")}</dd>
        <dt>В ролях</dt>
        <dd>
          {CARD.cast.map((person) => (
            <div key={person.name}>
              {person.name} — {person.role}
            </div>
          ))}
        </dd>
      </dl>

      <section className="section">
        <h3>отзывы</h3>
        {CARD.reviews.map((review) => (
          <div key={review.author} className="review">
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
        {CARD.collections.map((collection) => (
          <div key={collection.title} className="collection">
            <span>{collection.title}</span>
            <span className="film-meta">
              {collection.owner} · {collection.isPublic ? "публичная" : "приватная"}
            </span>
          </div>
        ))}
      </section>
    </>
  );
}

function Collections() {
  return (
    <>
      <h2 className="page-title">коллекции</h2>
      {COLLECTIONS.map((collection) => (
        <div key={collection.title} className="collection">
          <span>{collection.title}</span>
          <span className="film-meta">
            {collection.owner} · {collection.isPublic ? "публичная" : "приватная"} ·{" "}
            {collection.films.length} фильма
          </span>
        </div>
      ))}
    </>
  );
}

function Step({ step, admin }: { step: PanelStep; admin: boolean }) {
  if (step.kind === "question") {
    return <div className="step step-question">{step.text}</div>;
  }
  if (step.kind === "thinking") {
    if (!admin) {
      return null;
    }
    return (
      <div className="step">
        <div className="step-label">рассуждение</div>
        <div className="step-thinking">{step.text}</div>
      </div>
    );
  }
  if (step.kind === "text") {
    return <div className="step">{step.text}</div>;
  }
  if (step.kind === "tool") {
    return (
      <div className="step">
        <div className="step-label">
          <span>тул {step.name}</span>
          <span className={step.decision === "allowed" ? "pill pill-ok" : "pill pill-refused"}>
            {step.decision === "allowed" ? "разрешено" : "отказ"}
          </span>
        </div>
        <pre className="step-sql">{step.sql}</pre>
        {step.reason !== undefined && <div className="step-reason">{step.reason}</div>}
        {step.rows !== undefined && (
          <div className="step-rows">
            {step.rows.map((row, index) => (
              <div key={index}>
                {row.map((cell, cellIndex) => (
                  <span key={cellIndex}>{String(cell)}</span>
                ))}
              </div>
            ))}
          </div>
        )}
      </div>
    );
  }
  return (
    <div className="step">
      <div className="step-label">
        <span>ответ</span>
        <span className="pill pill-ok">{step.rows.length} строки</span>
      </div>
      {step.text}
    </div>
  );
}
