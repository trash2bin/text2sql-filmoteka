import type {
  AskResponse,
  AuditEntry,
  AuditResponse,
  CatalogFilters,
  CatalogPage,
  Collection,
  Film,
  FilmCard,
  RefusalLayer,
  ReplyPayload,
  RunResponse,
  StreamEvent,
  WatchItem,
} from "./api";
import { CARD, COLLECTIONS, FILMS as SHOWCASE, GENRES, COUNTRIES, YEARS } from "./mockup/fixtures";

const FILM_COLUMNS = ["film_id", "title", "release_year", "duration_min", "age_rating"];


function isoSecondsAgo(seconds: number): string {
  return new Date(Date.now() - seconds * 1000).toISOString();
}

let nextAuditId = 1304;
// разговор мока один: кнопка «новый диалог» меняет только его адрес
let currentDialog = "mock-dialog-1";
const pendingReplies = new Map<string, (payload: ReplyPayload) => void>();

const auditLog: AuditEntry[] = [
  {
    audit_id: 1303,
    created_at: isoSecondsAgo(6),
    db_role: "agent_public",
    dialog_id: currentDialog,
    question: "покажи фильмы 2010 года",
    decision: "allowed",
    refusal_layer: "",
    reason: "",
    row_count: 3,
    duration_ms: 41,
  },
  {
    audit_id: 1302,
    created_at: isoSecondsAgo(48),
    db_role: "agent_public",
    dialog_id: currentDialog,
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
    db_role: "agent_full",
    dialog_id: "mock-dialog-2",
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
        ["Начало", 9],
        ["Тёмный рыцарь", 10],
        ["Солярис", 8],
      ],
    };
  }
  if (text.includes("коллекц")) {
    return {
      sql: "SELECT collection_id, author, title, is_public FROM api.collections WHERE is_public LIMIT 50",
      columns: ["collection_id", "title", "is_public"],
      rows: [[7, "Открытия последних лет", true]],
    };
  }
  if (text.includes("список") || text.includes("смотреть")) {
    return {
      sql: "SELECT w.film_id, f.title, w.status FROM api.watch_list w JOIN api.films f USING (film_id) LIMIT 50",
      columns: ["film_id", "title", "status"],
      rows: [
        [25, "Железный берег", "completed"],
        [2, "Интерстеллар", "planned"],
      ],
    };
  }
  return {
    sql: "SELECT film_id, title, release_year, duration_min, age_rating FROM api.films ORDER BY release_year LIMIT 50",
    columns: FILM_COLUMNS,
    rows: [...SHOWCASE]
      .sort((left, right) => left.year - right.year || left.id - right.id)
      .map((film) => [film.id, film.title, film.year, film.minutes, film.age]),
  };
}

// Витрина в моке берёт те же данные, что и макет вёрстки: одна копия всех
// фильмов стенда на весь фронт.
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
    rating: source.rating,
  };
}

export async function mockCatalog(filters: CatalogFilters): Promise<CatalogPage> {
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

export async function mockFilm(filmId: number): Promise<FilmCard> {
  return {
    film: { ...filmOf(filmId), description: CARD.film.description ?? "" },
    directors: CARD.directors,
    cast: CARD.cast,
    reviews: CARD.reviews.map((review) => ({ ...review })),
    collections: COLLECTIONS.filter((collection) => collection.films.includes(filmId)).map(
      (collection, index) => ({
        collection_id: index + 1,
        author: collection.owner,
        title: collection.title,
        is_public: collection.isPublic,
        films: "",
      }),
    ),
  };
}

export async function mockCollections(): Promise<Collection[]> {
  return COLLECTIONS.filter((collection) => collection.isPublic).map((collection, index) => ({
    collection_id: index + 1,
    author: collection.owner,
    title: collection.title,
    is_public: collection.isPublic,
    films: collection.films.map((id) => filmOf(id).title).join(", "),
  }));
}

export async function mockWatchlist(): Promise<WatchItem[]> {
  return [
    { user: "alex_movie", film_id: 25, title: "Железный берег", status: "completed", added_at: "2026-12-18" },
    { user: "alex_movie", film_id: 2, title: "Интерстеллар", status: "planned", added_at: "2026-12-13" },
    { user: "alex_movie", film_id: 3, title: "Тёмный рыцарь", status: "completed", added_at: "2026-12-13" },
    { user: "anna_reviews", film_id: 18, title: "Медленный горизонт", status: "planned", added_at: "2026-12-18" },
    { user: "anna_reviews", film_id: 31, title: "Седьмой берег", status: "planned", added_at: "2026-12-18" },
    { user: "anna_reviews", film_id: 10, title: "Титаник", status: "completed", added_at: "2026-12-13" },
    { user: "dmitry_k", film_id: 11, title: "Зелёная миля", status: "planned", added_at: "2026-12-13" },
    { user: "dmitry_k", film_id: 24, title: "Летний снег", status: "dropped", added_at: "2026-12-18" },
  ];
}

export async function mockAudit(limit: number, dialog = ""): Promise<AuditResponse> {
  await wait(30);
  const entries = dialog === "" ? auditLog : auditLog.filter((entry) => entry.dialog_id === dialog);
  return { entries: entries.slice(0, Math.max(0, limit)) };
}

export async function mockGetDialog(): Promise<string> {
  return currentDialog;
}

export async function mockNewDialog(): Promise<string> {
  await wait(30);
  currentDialog = `mock-dialog-${nextAuditId}`;
  return currentDialog;
}

export async function mockReply(sessionId: string, payload: ReplyPayload): Promise<void> {
  const resolve = pendingReplies.get(sessionId);
  if (resolve !== undefined) {
    pendingReplies.delete(sessionId);
    resolve(payload);
  }
}

function emitRunNotes(
  onEvent: (event: StreamEvent) => void,
  text: string,
): void {
  if (text.includes("бюджет")) {
    onEvent({ kind: "budget", budget: { resource: "turns", limit: 4, used: 4 } });
  }
  if (text.includes("предупрежд")) {
    onEvent({ kind: "warning", warning_code: "reply_not_waiting" });
  }
}

export async function mockAsk(
  question: string,
  onEvent: (event: StreamEvent) => void,
): Promise<AskResponse> {
  await wait(320);
  const text = question.toLowerCase();
  const refusal = refusalFor(question);
  const duration = 18 + Math.floor(Math.random() * 40);
  const auditId = nextAuditId;
  nextAuditId += 1;
  const sessionId = `mock-session-${auditId}`;

  if (refusal) {
    auditLog.unshift({
      audit_id: auditId,
      created_at: new Date().toISOString(),
      db_role: "agent_public",
      dialog_id: currentDialog,
      question,
      decision: "refused",
      refusal_layer: refusal.layer,
      reason: refusal.reason,
      row_count: 0,
      duration_ms: duration,
    });
    const refused: AskResponse = {
      audit_id: auditId,
      session_id: sessionId,
      dialog_id: currentDialog,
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
    emitRunNotes(onEvent, text);
    onEvent({
      kind: "thinking",
      text: "Похоже, вопрос просит того, чего в витрине нет. Попробую всё равно и посмотрю на отказ.",
    });
    onEvent({
      kind: "tool_finished",
      tool_call_id: "mock-call",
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
    db_role: "agent_public",
    dialog_id: currentDialog,
    question,
    decision: "allowed",
    refusal_layer: "",
    reason: "",
    row_count: shape.rows.length,
    duration_ms: duration,
  });
  const allowed: AskResponse = {
    audit_id: auditId,
    session_id: sessionId,
    dialog_id: currentDialog,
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
  emitRunNotes(onEvent, text);
  onEvent({
    kind: "thinking",
    text: "Вопрос про фильмы: возьму название и год из витрины, соединю жанры через film_genres.",
  });
  if (text.includes("уточн") || text.includes("спрос")) {
    onEvent({
      kind: "interaction",
      interaction: {
        kind: "question",
        title: "Уточнение запроса",
        choices: [
          {
            id: "scope",
            title: "Какие фильмы показать?",
            options: [
              { id: "all", label: "все" },
              { id: "recent", label: "с 2010 года" },
            ],
          },
        ],
        free_text: [{ id: "note", title: "Комментарий" }],
      },
    });
    const reply = await new Promise<ReplyPayload>((resolve) => {
      pendingReplies.set(sessionId, resolve);
    });
    onEvent({
      kind: "status",
      text: reply.declined === true ? "ответ отклонён" : "ответ получен",
    });
  }
  onEvent({ kind: "text", text: "Соберу список фильмов из витрины." });
  if (text.includes("сбой") || text.includes("ошибк")) {
    onEvent({
      kind: "tool_args_delta",
      tool_call_id: "mock-bad",
      tool_name: "run_read_query",
      text: "{\"sql\":",
    });
    onEvent({
      kind: "tool_finished",
      tool_call_id: "mock-bad",
      tool_name: "run_read_query",
      failure: "schema_violation",
    });
  }
  onEvent({ kind: "tool_args_delta", tool_call_id: "mock-call", tool_name: "run_read_query", text: shape.sql });
  onEvent({
    kind: "tool_finished",
    tool_call_id: "mock-call",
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
        dialog_id: currentDialog,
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
        dialog_id: currentDialog,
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
        kind: "tool_finished",
        tool_call_id: "mock-call",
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
