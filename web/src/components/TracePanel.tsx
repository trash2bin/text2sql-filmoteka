import type { Outcome, StreamEvent } from "../api";
import { budgetText, decisionWord, failureWord, rowsWord, warningWord } from "../format";
import { Markdown } from "./Markdown";

interface Props {
  events: StreamEvent[];
  /** итоговый текст: те же слова в ходе прогона не повторяем */
  answerText?: string;
}

export interface Step {
  kind: "text" | "thinking" | "tool" | "note";
  callId?: string;
  text: string;
  tool?: string;
  sql?: string;
  decision?: string;
  reason?: string;
  rows?: number;
  duration?: number;
}

function toolStep(callId: string, tool: string, outcome: Outcome | undefined): Step {
  return {
    kind: "tool",
    callId,
    text: "",
    tool,
    sql: outcome?.sql ?? outcome?.raw_sql ?? "",
    decision: outcome?.decision,
    reason: outcome?.reason,
    rows: outcome?.row_count,
    duration: outcome?.duration_ms,
  };
}

/**
 * Собирает кадры в шаги. Фрагменты аргументов тула не показываются: пока вызов
 * не завершён, в них половина JSON, а после завершения есть готовый запрос.
 */
export function traceSteps(events: StreamEvent[], answerText = ""): Step[] {
  const steps: Step[] = [];
  const answer = answerText.trim();
  let text = "";
  const flushText = () => {
    const collected = text.trim();
    text = "";
    if (collected === "" || collected === answer) {
      return;
    }
    steps.push({ kind: "text", text: collected });
  };
  for (const event of events) {
    switch (event.kind) {
      case "text":
        text += event.text ?? "";
        break;
      // рассуждение приходит только в админ-режиме и приходит дельтами
      case "thinking": {
        flushText();
        const last = steps[steps.length - 1];
        if (last !== undefined && last.kind === "thinking") {
          last.text += event.text ?? "";
          break;
        }
        steps.push({ kind: "thinking", text: event.text ?? "" });
        break;
      }
      case "tool_args_delta": {
        flushText();
        const callId = event.tool_call_id ?? "";
        const last = steps[steps.length - 1];
        if (
          last !== undefined &&
          last.kind === "tool" &&
          last.decision === undefined &&
          last.callId === callId
        ) {
          break;
        }
        steps.push({ kind: "tool", callId, text: "", tool: event.tool_name ?? "tool" });
        break;
      }
      case "tool_result": {
        flushText();
        const step = toolStep("", event.tool_name ?? "tool", event.outcome);
        // старые записи журнала: исход приходил без номера вызова
        const pending = steps.findIndex(
          (candidate) => candidate.kind === "tool" && candidate.decision === undefined,
        );
        if (pending >= 0) {
          steps[pending] = { ...step, callId: steps[pending]?.callId };
          break;
        }
        steps.push(step);
        break;
      }
      case "final_text":
        if (event.text !== undefined && event.text !== "" && !text.includes(event.text)) {
          flushText();
          text = event.text;
        }
        break;
      case "tool_finished": {
        if (event.outcome !== undefined) {
          flushText();
          const callId = event.tool_call_id ?? "";
          const step = toolStep(callId, event.tool_name ?? "tool", event.outcome);
          const index = steps.findIndex(
            (candidate) => candidate.kind === "tool" && callId !== "" && candidate.callId === callId,
          );
          if (index >= 0) {
            steps[index] = step;
          } else {
            steps.push(step);
          }
          break;
        }
        if (event.failure === undefined || event.failure === "") {
          break;
        }
        flushText();
        const failure = `вызов инструмента отклонён: ${failureWord(event.failure)}`;
        const pending = steps.findIndex(
          (candidate) =>
            candidate.kind === "tool" &&
            candidate.decision === undefined &&
            (event.tool_call_id ?? "") !== "" &&
            candidate.callId === event.tool_call_id,
        );
        if (pending >= 0) {
          steps[pending] = { kind: "note", callId: event.tool_call_id, text: failure };
          break;
        }
        steps.push({ kind: "note", text: failure });
        break;
      }
      case "warning":
        flushText();
        steps.push({ kind: "note", text: `предупреждение: ${warningWord(event.warning_code)}` });
        break;
      case "budget":
        flushText();
        steps.push({ kind: "note", text: budgetText(event.budget) });
        break;
      case "failed":
        flushText();
        steps.push({ kind: "note", text: "прогон завершился ошибкой" });
        break;
      case "cancelled":
        flushText();
        steps.push({ kind: "note", text: "прогон отменён" });
        break;
      case "status":
        flushText();
        if (event.text !== undefined && event.text !== "") {
          steps.push({ kind: "note", text: event.text });
        }
        break;
      default:
        break;
    }
  }
  flushText();
  return steps;
}

export function TracePanel({ events, answerText = "" }: Props) {
  const steps = traceSteps(events, answerText);
  if (steps.length === 0) {
    return null;
  }
  return (
    <ol className="trace">
      {steps.map((step, index) => (
        <li className="trace-step" data-kind={step.kind} key={index}>
          {step.kind === "text" && (
            <div className="trace-text">
              <Markdown text={step.text} />
            </div>
          )}
          {step.kind === "thinking" && (
            <div className="trace-thinking">
              <span className="trace-label">рассуждение</span>
              {step.text}
            </div>
          )}
          {step.kind === "note" && <p className="trace-note">{step.text}</p>}
          {step.kind === "tool" && <ToolStep step={step} />}
        </li>
      ))}
    </ol>
  );
}

function ToolStep({ step }: { step: Step }) {
  const done = step.decision !== undefined;
  return (
    <>
      <p className="trace-tool">
        <code>{step.tool}</code>
        {!done && <span className="trace-meta">готовит запрос</span>}
        {done && (
          <span className={`trace-decision trace-${step.decision ?? ""}`}>
            {decisionWord(step.decision ?? "")}
          </span>
        )}
        {step.rows !== undefined && (
          <span className="trace-meta">
            {step.rows} {rowsWord(step.rows)}
            {step.duration !== undefined ? ` · ${step.duration} мс` : ""}
          </span>
        )}
      </p>
      {step.sql !== undefined && step.sql !== "" && <pre className="code">{step.sql}</pre>}
      {step.reason !== undefined && step.reason !== "" && (
        <p className="trace-reason">{step.reason}</p>
      )}
    </>
  );
}
