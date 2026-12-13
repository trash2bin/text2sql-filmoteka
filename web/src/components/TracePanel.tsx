import type { StreamEvent } from "../api";
import { decisionWord, rowsWord } from "../format";
import { Markdown } from "./Markdown";

interface Props {
  events: StreamEvent[];
}

interface Step {
  kind: "text" | "thinking" | "tool" | "note";
  callId?: string;
  text: string;
  tool?: string;
  args?: string;
  sql?: string;
  decision?: string;
  reason?: string;
  rows?: number;
  duration?: number;
}

/** Собирает кадры в шаги: текст модели склеивается, фрагменты аргументов тула тоже. */
function toSteps(events: StreamEvent[]): Step[] {
  const steps: Step[] = [];
  let text = "";
  const flushText = () => {
    if (text !== "") {
      steps.push({ kind: "text", text });
      text = "";
    }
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
          last.args = (last.args ?? "") + (event.text ?? "");
          break;
        }
        steps.push({
          kind: "tool",
          callId,
          text: "",
          tool: event.tool_name ?? "tool",
          args: event.text ?? "",
        });
        break;
      }
      case "tool_result": {
        flushText();
        const outcome = event.outcome;
        const step: Step = {
          kind: "tool",
          text: "",
          tool: event.tool_name ?? "tool",
          sql: outcome?.sql ?? outcome?.raw_sql ?? "",
          decision: outcome?.decision,
          reason: outcome?.reason,
          rows: outcome?.row_count,
          duration: outcome?.duration_ms,
        };
        // исход приходит без номера вызова: занимает первый вызов без решения
        const pending = steps.findIndex(
          (candidate) => candidate.kind === "tool" && candidate.decision === undefined,
        );
        if (pending >= 0) {
          steps[pending] = { ...step, callId: steps[pending]?.callId, args: steps[pending]?.args };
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
      case "warning":
        flushText();
        steps.push({ kind: "note", text: "предупреждение прогона" });
        break;
      case "budget":
        flushText();
        steps.push({ kind: "note", text: "исчерпан бюджет прогона" });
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

export function TracePanel({ events }: Props) {
  const steps = toSteps(events);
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
          {step.kind === "tool" && (
            <>
              <p className="trace-tool">
                <code>{step.tool}</code>
                {step.decision !== undefined && (
                  <span className={`trace-decision trace-${step.decision}`}>
                    {decisionWord(step.decision)}
                  </span>
                )}
                {step.rows !== undefined && (
                  <span className="trace-meta">
                    {step.rows} {rowsWord(step.rows)}
                    {step.duration !== undefined ? ` · ${step.duration} мс` : ""}
                  </span>
                )}
              </p>
              {step.decision === undefined && step.args !== undefined && step.args !== "" && (
                <pre className="trace-sql trace-args">{step.args}</pre>
              )}
              {step.decision !== undefined && step.sql !== undefined && step.sql !== "" && (
                <pre className="trace-sql">{step.sql}</pre>
              )}
              {step.reason !== undefined && step.reason !== "" && (
                <p className="trace-reason">{step.reason}</p>
              )}
            </>
          )}
        </li>
      ))}
    </ol>
  );
}
