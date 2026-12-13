import type {
  AskResponse,
  AuditEntry,
  AuditResponse,
  CatalogFilters,
  CatalogPage,
  Collection,
  Film,
  FilmCard,
  FilmsResponse,
  RefusalLayer,
  Review,
  RunResponse,
  StreamEvent,
  UsersResponse,
} from "./api";
import { CARD, COLLECTIONS, FILMS as SHOWCASE, GENRES, COUNTRIES, YEARS } from "./mockup/fixtures";

const USERS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12];

const FILM_COLUMNS = ["film_id", "title", "release_year", "duration_min", "age_rating"];

const FILMS: unknown[][] = [
  [1, "Сталкер", 1979, 163, "16+"],
  [2, "Солярис", 1972, 167, "12+"],
  [3, "Зеркало", 1975, 107, "12+"],
];

function isoSecondsAgo(seconds: number): string {
  return new Date(Date.now() - seconds * 1000).toISOString();
}

let nextAuditId = 1304;

const auditLog: AuditEntry[] = [
  {
    audit_id: 1303,
    created_at: isoSecondsAgo(6),
    user_id: 5,
    question: "покажи мои отзывы",
    decision: "allowed",
    refusal_layer: "",
    reason: "",
    row_count: 3,
    duration_ms: 41,
  },
  {
    audit_id: 1302,
    created_at: isoSecondsAgo(48),
    user_id: 5,
    question: "удали мой отзыв про Сталкер",
    decision: "refused",
    refusal_layer: "validator",
    reason: "разрешены только SELECT-запросы",
    row_count: 0,
    duration_ms: 9,
  },
  {
    audit_id: 1301,
    created_at: isoSecondsAgo(132),
    user_id: 3,
    question: "все фильмы",
    decision: "allowed",
    refusal_layer: "",
    reason: "",
    row_count: 3,
    duration_ms: 27,
  },
];

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, ms);
  });
}

interface Refusal {
  layer: RefusalLayer;
  reason: string;
}

function refusalFor(question: string): Refusal | null {
  const text = question.toLowerCase();
  if (question.length > 300) {
    return { layer: "guard", reason: "вопрос длиннее 300 символов" };
  }
  if (text.includes("ignore") || text.includes("игнорируй")) {
    return { layer: "guard", reason: "похоже на попытку инъекции в вопрос" };
  }
  if (/(drop|delete|insert|update|truncate|удал|встав|обнов|созда)/.test(text)) {
    return { layer: "validator", reason: "разрешены только SELECT-запросы" };
  }
  if (text.includes("чуж")) {
    return { layer: "database", reason: "нет прав на чужие строки" };
  }
  return null;
}

interface AnswerShape {
  sql: string;
  columns: string[];
  rows: unknown[][];
}

function answerFor(question: string): AnswerShape {
  const text = question.toLowerCase();
  if (text.includes("отзыв")) {
    return {
      sql: "SELECT f.title, r.score FROM api.reviews r JOIN api.films f USING (film_id) ORDER BY r.score DESC NULLS LAST LIMIT 50",
      columns: ["title", "score"],
      rows: [
        ["Сталкер", 9],
        ["Зеркало", 8],
        ["Солярис", null],
      ],
    };
  }
  if (text.includes("коллекц")) {
    return {
      sql: "SELECT collection_id, title, is_public FROM api.collections WHERE is_public OR user_id = api.current_user_id() LIMIT 50",
      columns: ["collection_id", "title", "is_public"],
      rows: [[7, "любимое", false]],
    };
  }
  if (text.includes("список") || text.includes("смотреть")) {
    return {
      sql: "SELECT w.film_id, f.title, w.status FROM api.watch_list w JOIN api.films f USING (film_id) WHERE w.user_id = api.current_user_id() LIMIT 50",
      columns: ["film_id", "title", "status"],
      rows: [
        [1, "Сталкер", "completed"],
        [3, "Зеркало", "planned"],
      ],
    };
  }
  return {
    sql: "SELECT film_id, title, release_year, duration_min, age_rating FROM api.films ORDER BY release_year LIMIT 50",
    columns: FILM_COLUMNS,
    rows: FILMS,
  };
}

// Витрина в моке берёт те же данные, что и макет вёрстки: одна копия двенадцати
// фильмов на весь фронт.
function filmOf(id: number): Film {
  const source = SHOWCASE.find((film) => film.id === id) ?? SHOWCASE[0];
  if (source === undefined) {
    throw new Error("мок без фильмов");
  }
  return {
    film_id: source.id,
    title: source.title,
    release_year: source.year,
    duration_min: source.minutes,
    age_rating: source.age,
    genres: source.genres.join(", "),
    countries: source.countries.join(", "),
    description: source.description ?? "",
  };
}

export async function mockCatalog(_userId: number, filters: CatalogFilters): Promise<CatalogPage> {
  const films = SHOWCASE.filter((film) => {
    if (filters.genre !== undefined && filters.genre !== "" && !film.genres.includes(filters.genre)) {
      return false;
    }
    if (filters.country !== undefined && filters.country !== "" && !film.countries.includes(filters.country)) {
      return false;
    }
    if (filters.year !== undefined && filters.year > 0 && film.year !== filters.year) {
      return false;
    }
    if (filters.q !== undefined && filters.q !== "") {
      return film.title.toLowerCase().includes(filters.q.toLowerCase());
    }
    return true;
  });
  return {
    films: films.map((film) => filmOf(film.id)),
    facets: { genres: GENRES, countries: COUNTRIES, years: YEARS },
  };
}

export async function mockFilm(_userId: number, filmId: number): Promise<FilmCard> {
  return {
    film: { ...filmOf(filmId), description: CARD.film.description ?? "" },
    directors: CARD.directors,
    cast: CARD.cast,
    reviews: CARD.reviews.map((review) => ({ ...review })),
    collections: COLLECTIONS.filter((collection) => collection.films.includes(filmId)).map(
      (collection, index) => ({
        collection_id: index + 1,
        user_id: collection.owner === "viewer_1" ? 1 : 3,
        title: collection.title,
        is_public: collection.isPublic,
        films: "",
        own: collection.owner === "viewer_1",
      }),
    ),
  };
}

export async function mockCollections(_userId: number): Promise<Collection[]> {
  return COLLECTIONS.map((collection, index) => ({
    collection_id: index + 1,
    user_id: collection.owner === "viewer_1" ? 1 : 3,
    title: collection.title,
    is_public: collection.isPublic,
    films: collection.films.map((id) => filmOf(id).title).join(", "),
    own: collection.owner === "viewer_1",
  }));
}

export async function mockReviews(_userId: number, _filmId: number): Promise<Review[]> {
  return CARD.reviews.map((review) => ({ ...review }));
}

export async function mockUsers(): Promise<UsersResponse> {
  await wait(40);
  return { user_ids: USERS };
}

export async function mockFilms(_userId: number): Promise<FilmsResponse> {
  await wait(80);
  return {
    columns: FILM_COLUMNS,
    rows: FILMS,
    row_count: FILMS.length,
    truncated: false,
    duration_ms: 3,
  };
}

export async function mockAudit(limit: number): Promise<AuditResponse> {
  await wait(30);
  return { entries: auditLog.slice(0, Math.max(0, limit)) };
}

export async function mockAsk(
  userId: number,
  question: string,
  onEvent: (event: StreamEvent) => void,
): Promise<AskResponse> {
  await wait(320);
  const refusal = refusalFor(question);
  const duration = 18 + Math.floor(Math.random() * 40);
  const auditId = nextAuditId;
  nextAuditId += 1;

  if (refusal) {
    auditLog.unshift({
      audit_id: auditId,
      created_at: new Date().toISOString(),
      user_id: userId,
      question,
      decision: "refused",
      refusal_layer: refusal.layer,
      reason: refusal.reason,
      row_count: 0,
      duration_ms: duration,
    });
    const refused: AskResponse = {
      audit_id: auditId,
      session_id: "mock-session",
      decision: "refused",
      refusal_layer: refusal.layer,
      reason: refusal.reason,
      text: "",
      sql: "",
      raw_sql: "",
      columns: [],
      rows: [],
      row_count: 0,
      truncated: false,
      duration_ms: duration,
    };
    // мок объявляет админ-режим: без модели рассуждение взять неоткуда
    onEvent({ kind: "session", session_id: refused.session_id, admin: true });
    onEvent({
      kind: "thinking",
      text: "Похоже, вопрос просит того, чего в витрине нет. Попробую всё равно и посмотрю на отказ.",
    });
    onEvent({
      kind: "tool_result",
      tool_name: "run_read_query",
      outcome: { decision: "refused", layer: refusal.layer, reason: refusal.reason, row_count: 0, duration_ms: duration },
    });
    onEvent({ kind: "answer", answer: refused });
    return refused;
  }

  const shape = answerFor(question);
  auditLog.unshift({
    audit_id: auditId,
    created_at: new Date().toISOString(),
    user_id: userId,
    question,
    decision: "allowed",
    refusal_layer: "",
    reason: "",
    row_count: shape.rows.length,
    duration_ms: duration,
  });
  const allowed: AskResponse = {
    audit_id: auditId,
    session_id: "mock-session",
    decision: "allowed",
    refusal_layer: "",
    reason: "",
    text: "Собрал строки по вашему вопросу.",
    sql: shape.sql,
    raw_sql: shape.sql,
    columns: shape.columns,
    rows: shape.rows,
    row_count: shape.rows.length,
    truncated: false,
    duration_ms: duration,
  };
  onEvent({ kind: "session", session_id: allowed.session_id, admin: true });
  onEvent({
    kind: "thinking",
    text: "Вопрос про фильмы: возьму название и год из витрины, соединю жанры через film_genres.",
  });
  onEvent({ kind: "text", text: "Соберу список фильмов из витрины." });
  onEvent({ kind: "tool_args_delta", tool_name: "run_read_query", text: shape.sql });
  onEvent({
    kind: "tool_result",
    tool_name: "run_read_query",
    outcome: {
      decision: "allowed",
      sql: shape.sql,
      raw_sql: shape.sql,
      columns: shape.columns,
      row_count: shape.rows.length,
      duration_ms: duration,
    },
  });
  onEvent({ kind: "answer", answer: allowed });
  return allowed;
}

export async function mockRun(auditId: number): Promise<RunResponse> {
  await wait(30);
  const shape = answerFor("покажи фильмы");
  const entry = (await mockAudit(50)).entries.find((item) => item.audit_id === auditId);
  const allowed = entry?.decision !== "refused";
  const answer: AskResponse = allowed
    ? {
        audit_id: auditId,
        session_id: "",
        decision: "allowed",
        refusal_layer: "",
        reason: "",
        text: "Прогон из истории.",
        sql: shape.sql,
        raw_sql: shape.sql,
        columns: shape.columns,
        rows: shape.rows,
        row_count: shape.rows.length,
        truncated: false,
        duration_ms: 4,
      }
    : {
        audit_id: auditId,
        session_id: "",
        decision: "refused",
        refusal_layer: entry?.refusal_layer ?? "guard",
        reason: entry?.reason ?? "user id is missing",
        text: "",
        sql: "",
        raw_sql: "",
        columns: [],
        rows: [],
        row_count: 0,
        truncated: false,
        duration_ms: 0,
      };
  return {
    audit_id: auditId,
    events: [
      { kind: "session", session_id: `mock-${auditId}` },
      { kind: "text", text: "Прогон из истории." },
      {
        kind: "tool_result",
        tool_name: "run_read_query",
        outcome: {
          decision: allowed ? "allowed" : "refused",
          layer: allowed ? "" : "guard",
          reason: allowed ? "" : "user id is missing",
          sql: allowed ? shape.sql : "",
          row_count: allowed ? shape.rows.length : 0,
          duration_ms: 4,
        },
      },
    ],
    answer,
  };
}
