import { ApiError } from "./api";
import type { BudgetEvent } from "./api";

export function errorText(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message;
  }
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}

/** Коды решения приходят с сервера, подписи делает интерфейс. */
export function decisionWord(decision: string | undefined): string {
  switch (decision) {
    case "allowed":
      return "разрешено";
    case "answered":
      return "без запроса";
    case "refused":
      return "отказ";
    default:
      return decision ?? "";
  }
}

/** Слои отказа приходят кодом, подписи делает интерфейс. */
export function layerWord(layer: string | undefined): string {
  switch (layer) {
    case "guard":
      return "проверка запроса";
    case "llm":
      return "модель";
    case "validator":
      return "проверка запроса";
    case "database":
      return "исполнение";
    default:
      return layer ?? "";
  }
}

export function hoursText(minutes: number): string {
  return (minutes / 60).toFixed(2).replace(".", ",");
}

export function ratingText(rating: number): string {
  return rating.toFixed(1).replace(".", ",");
}

export function statusWord(status: string): string {
  switch (status) {
    case "planned":
      return "хочу посмотреть";
    case "watching":
      return "смотрю";
    case "completed":
      return "посмотрел";
    case "dropped":
      return "бросил";
    default:
      return status;
  }
}

/** Причины провала вызова тула приходят кодом, подписи делает интерфейс. */
export function failureWord(failure: string): string {
  switch (failure) {
    case "schema_violation":
      return "аргументы не по схеме";
    case "arguments_too_large":
      return "аргументы слишком велики";
    case "arguments_invalid_json":
      return "аргументы не разобраны";
    case "unknown_tool":
      return "неизвестный инструмент";
    case "call_limit":
      return "исчерпан предел вызовов";
    case "budget":
      return "исчерпан бюджет прогона";
    case "timeout":
      return "истекло время вызова";
    case "cancelled":
      return "вызов отменён";
    case "interrupted":
      return "вызов прерван";
    case "unavailable":
      return "инструмент недоступен на финальном турне";
    case "tool_error":
      return "ошибка инструмента";
    default:
      return failure;
  }
}

/** Коды предупреждений и ресурсы бюджета приходят структурно, подписи делает интерфейс. */
export function warningWord(code: string | undefined): string {
  switch (code) {
    case "reply_not_waiting":
      return "сессия не ждёт ответа";
    case undefined:
    case "":
      return "предупреждение прогона";
    default:
      return code;
  }
}

export function budgetText(budget: BudgetEvent | undefined): string {
  if (budget === undefined) {
    return "исчерпан бюджет прогона";
  }
  const resource = budgetWord(budget.resource);
  if (budget.limit !== undefined && budget.used !== undefined) {
    return `бюджет: ${resource} ${budget.used}/${budget.limit}`;
  }
  return `бюджет: ${resource}`;
}

function budgetWord(resource: string): string {
  switch (resource) {
    case "turns":
      return "турны";
    case "tool_calls":
      return "вызовы тулов";
    case "cost":
      return "стоимость";
    case "duration":
      return "время";
    default:
      return resource;
  }
}

export function rowsWord(count: number): string {
  const mod10 = count % 10;
  const mod100 = count % 100;
  if (mod10 === 1 && mod100 !== 11) {
    return "строка";
  }
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) {
    return "строки";
  }
  return "строк";
}

export function clock(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return "--:--:--";
  }
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

export function cellText(value: unknown): string {
  if (value === null || value === undefined) {
    return "null";
  }
  if (typeof value === "string") {
    return value;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return JSON.stringify(value);
}
