import { useState } from "react";
import type { Interaction, ReplyPayload } from "../api";

interface Props {
  interaction: Interaction;
  disabled: boolean;
  onSubmit: (payload: ReplyPayload) => void;
}

export function InteractionCard({ interaction, disabled, onSubmit }: Props) {
  const [values, setValues] = useState<Record<string, string[]>>({});
  const [texts, setTexts] = useState<Record<string, string>>({});

  function choose(questionId: string, value: string, multiple: boolean) {
    setValues((current) => {
      const selected = current[questionId] ?? [];
      const next = multiple
        ? selected.includes(value)
          ? selected.filter((item) => item !== value)
          : [...selected, value]
        : [value];
      return { ...current, [questionId]: next };
    });
  }

  function submit() {
    const answers = interaction.questions.map((question) => ({
      question_id: question.id,
      values: values[question.id] ?? [],
      text: texts[question.id] ?? "",
    }));
    onSubmit({ answers });
  }

  return (
    <article className="card card-question">
      <p className="card-title">{interaction.title ?? "модель спрашивает"}</p>
      {interaction.questions.map((question) => (
        <div className="question" key={question.id}>
          <p className="question-title">{question.title}</p>
          {(question.options ?? []).map((option) => (
            <label className="option" key={option.id}>
              <input
                type={question.kind === "multi_choice" ? "checkbox" : "radio"}
                name={question.id}
                checked={(values[question.id] ?? []).includes(option.id)}
                disabled={disabled}
                onChange={() => choose(question.id, option.id, question.kind === "multi_choice")}
              />
              <span>{option.label}</span>
            </label>
          ))}
          {question.kind === "text" && (
            <input
              className="option-input"
              type="text"
              value={texts[question.id] ?? ""}
              disabled={disabled}
              onChange={(event) =>
                setTexts((current) => ({ ...current, [question.id]: event.target.value }))
              }
            />
          )}
        </div>
      ))}
      <div className="question-actions">
        <button type="button" disabled={disabled} onClick={submit}>
          ответить
        </button>
        <button
          type="button"
          className="secondary"
          disabled={disabled}
          onClick={() => onSubmit({ declined: true })}
        >
          пропустить
        </button>
      </div>
    </article>
  );
}
