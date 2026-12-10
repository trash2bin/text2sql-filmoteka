export type Decision = "allowed" | "answered" | "refused";

export type RefusalLayer = "" | "guard" | "llm" | "validator" | "database";

export interface UsersResponse {
  user_ids: number[];
}

export interface FilmsResponse {
  columns: string[];
  rows: unknown[][];
  row_count: number;
  truncated: boolean;
  duration_ms: number;
}

export interface AuditEntry {
  audit_id: number;
  created_at: string;
  user_id: number;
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

/** Вид вопроса выводится из списка: ядро присылает два отдельных списка. */
export interface Interaction {
  id?: string;
  title?: string;
  free_text?: FreeTextQuestion[];
  choices?: ChoiceQuestion[];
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
  | "answer"
  | "error";

export interface StreamEvent {
  kind: StreamKind;
  session_id?: string;
  text?: string;
  tool_call_id?: string;
  tool_name?: string;
  interaction?: Interaction;
  outcome?: Outcome;
  answer?: AskResponse;
  error?: string;
}

export interface ReplyPayload {
  text?: string;
  answers?: { question_id: string; values?: string[]; text?: string }[];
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

export async function getUsers(): Promise<number[]> {
  const mock = await mockModule();
  if (mock) {
    return (await mock.mockUsers()).user_ids;
  }
  return (await request<UsersResponse>("/api/users")).user_ids;
}

export async function getFilms(userId: number): Promise<FilmsResponse> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockFilms(userId);
  }
  return request<FilmsResponse>(`/api/films?user_id=${encodeURIComponent(userId)}`);
}

export async function getAudit(limit: number, userId: number): Promise<AuditEntry[]> {
  const mock = await mockModule();
  if (mock) {
    return (await mock.mockAudit(limit)).entries.filter((entry) => entry.user_id === userId);
  }
  const query = `limit=${encodeURIComponent(limit)}&user_id=${encodeURIComponent(userId)}`;
  return (await request<AuditResponse>(`/api/audit?${query}`)).entries;
}

/** Вопрос открывает поток событий: кадры приходят по ходу прогона, ответ последним. */
export async function ask(
  userId: number,
  question: string,
  onEvent: (event: StreamEvent) => void,
): Promise<AskResponse> {
  const mock = await mockModule();
  if (mock) {
    return mock.mockAsk(userId, question, onEvent);
  }
  const response = await fetch("/api/ask", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ user_id: userId, question }),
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
