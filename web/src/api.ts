export type Decision = "allowed" | "answered" | "refused";

export type RefusalLayer = "" | "guard" | "llm" | "validator" | "database";

/** Витрина: строки каталога, карточка фильма, коллекции и отзывы. */
export interface Film {
  film_id: number;
  title: string;
  release_year: number;
  duration_min: number;
  age_rating: string;
  genres: string;
  countries: string;
  description?: string;
  rating?: number;
}

export interface Facets {
  genres: string[];
  countries: string[];
  years: number[];
}

export interface CatalogPage {
  films: Film[];
  facets: Facets;
}

export interface CatalogFilters {
  genre?: string;
  country?: string;
  year?: number;
  q?: string;
}

export interface Person {
  name: string;
  role?: string;
}

export interface Review {
  author: string;
  score: number;
  body: string;
  date: string;
}

export interface Collection {
  collection_id: number;
  author: string;
  title: string;
  is_public: boolean;
  films: string;
}

export interface WatchItem {
  user: string;
  film_id: number;
  title: string;
  status: string;
  added_at: string;
}

export interface FilmCard {
  film: Film;
  directors: string[];
  cast: Person[];
  reviews: Review[];
  collections: Collection[];
}

export interface AuditEntry {
  audit_id: number;
  created_at: string;
  /** разговор, в котором задан вопрос */
  dialog_id: string;
  /** профиль исполнения: имя роли, под которой шёл запрос */
  db_role: string;
  question: string;
  decision: Decision;
  refusal_layer: RefusalLayer;
  reason: string;
  row_count: number;
  duration_ms: number;
}

export interface AuditResponse {
  entries: AuditEntry[];
}

export interface AskResponse {
  audit_id: number;
  session_id: string;
  dialog_id: string;
  decision: Decision;
  refusal_layer: RefusalLayer;
  reason: string;
  text: string;
  sql: string;
  raw_sql: string;
  columns: string[];
  rows: unknown[][];
  row_count: number;
  truncated: boolean;
  duration_ms: number;
}

export interface Outcome {
  decision: Decision;
  layer?: RefusalLayer;
  reason?: string;
  sql?: string;
  raw_sql?: string;
  columns?: string[];
  row_count: number;
  truncated?: boolean;
  duration_ms: number;
}

export interface Option {
  id: string;
  label: string;
}

export interface FreeTextQuestion {
  id: string;
  title: string;
  required?: boolean;
}

export interface ChoiceQuestion {
  id: string;
  title: string;
  options: Option[];
  multiple?: boolean;
  required?: boolean;
}

/** Вид запроса и непрозрачная нагрузка тула; у опросника вопросы идут двумя списками. */
export interface Interaction {
  id?: string;
  kind?: string;
  title?: string;
  payload?: unknown;
  free_text?: FreeTextQuestion[];
  choices?: ChoiceQuestion[];
}

export interface BudgetEvent {
  resource: string;
  limit?: number;
  used?: number;
}

export type StreamKind =
  | "session"
  | "status"
  | "text"
  | "thinking"
  | "tool_args_delta"
  | "tool_started"
  | "tool_finished"
  | "tool_result"
  | "interaction"
  | "warning"
  | "budget"
  | "final_text"
  | "completed"
  | "failed"
  | "cancelled"
  | "superseded"
  | "expired"
  | "answer"
  | "error";

export interface StreamEvent {
  kind: StreamKind;
  session_id?: string;
  text?: string;
  tool_call_id?: string;
  tool_name?: string;
  interaction?: Interaction;
  /** типизированная причина провала вызова тула: подпись делает интерфейс */
  failure?: string;
  budget?: BudgetEvent;
  warning_code?: string;
  outcome?: Outcome;
  /** стоит только в первом кадре: сервер разрешил показывать рассуждение */
  admin?: boolean;
  answer?: AskResponse;
  error?: string;
}

export interface ReplyPayload {
  text?: string;
  answers?: { question_id: string; values?: string[]; text?: string }[];
  payload?: unknown;
  declined?: boolean;
  cancel?: boolean;
}

export class ApiError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

const mockFlag =
  import.meta.env.VITE_MOCK === "1" ||
  new URLSearchParams(window.location.search).get("mock") === "1";

/** Mock живёт только в dev-сборке: в prod import.meta.env.DEV статически false. */
export const isMock = import.meta.env.DEV && mockFlag;

type MockModule = typeof import("./mock");

async function mockModule(): Promise<MockModule | null> {
  if (!isMock) {
    return null;
  }
  return import("./mock");
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, init);
  const body: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    throw new ApiError(errorMessage(body) ?? `HTTP ${response.status}`, response.status);
  }
  if (body === null) {
    throw new ApiError("пустой ответ сервера", response.status);
  }
  return body as T;
}

function errorMessage(body: unknown): string | null {
  if (typeof body !== "object" || body === null || !("error" in body)) {
    return null;
  }
  const value = (body as { error: unknown }).error;
  return typeof value === "string" && value !== "" ? value : null;
}

export async function getCatalog(filters: CatalogFilters): Promise<CatalogPage> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockCatalog(filters);
  }
  const query = new URLSearchParams();
  if (filters.genre !== undefined && filters.genre !== "") {
    query.set("genre", filters.genre);
  }
  if (filters.country !== undefined && filters.country !== "") {
    query.set("country", filters.country);
  }
  if (filters.year !== undefined && filters.year > 0) {
    query.set("year", String(filters.year));
  }
  if (filters.q !== undefined && filters.q !== "") {
    query.set("q", filters.q);
  }
  const page = await request<CatalogPage>(`/api/catalog?${query.toString()}`);
  return {
    films: page.films ?? [],
    facets: {
      genres: page.facets?.genres ?? [],
      countries: page.facets?.countries ?? [],
      years: page.facets?.years ?? [],
    },
  };
}

export async function getFilm(filmId: number): Promise<FilmCard> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockFilm(filmId);
  }
  const card = await request<FilmCard>(`/api/films/${encodeURIComponent(filmId)}`);
  return {
    ...card,
    directors: card.directors ?? [],
    cast: card.cast ?? [],
    reviews: card.reviews ?? [],
    collections: card.collections ?? [],
  };
}

export async function getCollections(): Promise<Collection[]> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockCollections();
  }
  const body = await request<{ collections: Collection[] }>("/api/collections");
  return body.collections ?? [];
}

export async function getWatchlist(): Promise<WatchItem[]> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockWatchlist();
  }
  const body = await request<{ watchlist: WatchItem[] }>("/api/watchlist");
  return body.watchlist ?? [];
}

export async function getAudit(limit: number, dialog = ""): Promise<AuditEntry[]> {
  const mock = await mockModule();
  if (mock) {
    return (await mock.mockAudit(limit, dialog)).entries;
  }
  const query = new URLSearchParams({ limit: String(limit) });
  if (dialog !== "") {
    query.set("dialog", dialog);
  }
  return (await request<AuditResponse>(`/api/audit?${query.toString()}`)).entries ?? [];
}

/** Адрес текущего разговора: cookie HttpOnly, из скрипта её не прочитать. */
export async function getDialog(): Promise<string> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockGetDialog();
  }
  const body = await request<{ dialog_id: string }>("/api/dialog");
  return body.dialog_id;
}

/** Новый разговор: прежний остаётся в журнале, сервер ставит новую cookie. */
export async function newDialog(): Promise<string> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockNewDialog();
  }
  const body = await request<{ dialog_id: string }>("/api/dialog", { method: "POST" });
  return body.dialog_id;
}

/** Вопрос открывает поток событий: кадры приходят по ходу прогона, ответ последним. */
export async function ask(
  question: string,
  onEvent: (event: StreamEvent) => void,
): Promise<AskResponse> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockAsk(question, onEvent);
  }
  const response = await fetch("/api/ask", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ question }),
  });
  if (!response.ok || response.body === null) {
    const body: unknown = await response.json().catch(() => null);
    throw new ApiError(errorMessage(body) ?? `HTTP ${response.status}`, response.status);
  }
  return readStream(response.body, onEvent);
}

async function readStream(
  body: ReadableStream<Uint8Array>,
  onEvent: (event: StreamEvent) => void,
): Promise<AskResponse> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let answer: AskResponse | null = null;
  for (;;) {
    const chunk = await reader.read();
    if (chunk.done) {
      break;
    }
    buffer += decoder.decode(chunk.value, { stream: true });
    let index = buffer.indexOf("\n\n");
    while (index >= 0) {
      const frame = buffer.slice(0, index);
      buffer = buffer.slice(index + 2);
      index = buffer.indexOf("\n\n");
      const line = frame.split("\n").find((candidate) => candidate.startsWith("data: "));
      if (line === undefined) {
        continue;
      }
      const event = JSON.parse(line.slice("data: ".length)) as StreamEvent;
      if (event.kind === "error") {
        throw new ApiError(event.error ?? "поток прерван", 500);
      }
      onEvent(event);
      if (event.kind === "answer" && event.answer !== undefined) {
        answer = event.answer;
      }
    }
  }
  if (answer === null) {
    throw new ApiError("поток закончился без ответа", 500);
  }
  return answer;
}

export async function reply(sessionId: string, payload: ReplyPayload): Promise<void> {
  const mock = await mockModule();
  if (mock) {
    await mock.mockReply(sessionId, payload);
    return;
  }
  const response = await fetch(`/api/sessions/${encodeURIComponent(sessionId)}/reply`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) {
    const body: unknown = await response.json().catch(() => null);
    throw new ApiError(errorMessage(body) ?? `HTTP ${response.status}`, response.status);
  }
}

export interface RunResponse {
  audit_id: number;
  events: StreamEvent[];
  answer: AskResponse | null;
}

export async function getRun(auditId: number): Promise<RunResponse> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockRun(auditId);
  }
  return await request<RunResponse>(`/api/runs/${encodeURIComponent(auditId)}`);
}
