import { useEffect, useState } from "react";
import type { Interaction, ReplyPayload } from "../api";

interface Props {
  interaction: Interaction;
  disabled: boolean;
  onSubmit: (payload: ReplyPayload) => void;
}

export function InteractionCard({ interaction, disabled, onSubmit }: Props) {
  const [values, setValues] = useState<Record<string, string[]>>({});
  const [texts, setTexts] = useState<Record<string, string>>({});
  const [problem, setProblem] = useState("");

  // ядро шлёт следующий запрос без промежуточного кадра завершения тула: форма
  // начинается с чистых ответов, а не наследует прежние
  useEffect(() => {
    setValues({});
    setTexts({});
    setProblem("");
  }, [interaction]);

  const choices = interaction.choices ?? [];
  const freeText = interaction.free_text ?? [];
  const kind = interaction.kind ?? "question";
  const questionnaire = kind === "question" && (choices.length > 0 || freeText.length > 0);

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
    const answers: { question_id: string; values?: string[]; text?: string }[] = [];
    for (const question of choices) {
      const picked = values[question.id] ?? [];
      if (picked.length === 0) {
        if (question.required === true) {
          setProblem(`ответьте на вопрос: ${question.title}`);
          return;
        }
        continue;
      }
      answers.push({ question_id: question.id, values: picked });
    }
    for (const question of freeText) {
      const text = (texts[question.id] ?? "").trim();
      if (text === "") {
        if (question.required === true) {
          setProblem(`ответьте на вопрос: ${question.title}`);
          return;
        }
        continue;
      }
      answers.push({ question_id: question.id, text });
    }
    if (answers.length === 0) {
      setProblem("выберите вариант или введите ответ");
      return;
    }
    setProblem("");
    onSubmit({ answers });
  }

  if (!questionnaire) {
    return (
      <article className="card card-question">
        <p className="card-title">{interaction.title ?? "запрос модели"}</p>
        <p className="question-title">вид запроса: {kind}</p>
        {interaction.payload !== undefined && (
          <pre className="payload">{JSON.stringify(interaction.payload, null, 2)}</pre>
        )}
        <div className="question-actions">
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

  return (
    <article className="card card-question">
      <p className="card-title">{interaction.title ?? "модель спрашивает"}</p>
      {choices.map((question) => (
        <div className="question" key={question.id}>
          <p className="question-title">{question.title}</p>
          {question.options.map((option) => (
            <label className="option" key={option.id}>
              <input
                type={question.multiple === true ? "checkbox" : "radio"}
                name={question.id}
                checked={(values[question.id] ?? []).includes(option.id)}
                disabled={disabled}
                onChange={() => choose(question.id, option.id, question.multiple === true)}
              />
              <span>{option.label}</span>
            </label>
          ))}
        </div>
      ))}
      {freeText.map((question) => (
        <div className="question" key={question.id}>
          <p className="question-title">{question.title}</p>
          <input
            className="option-input"
            type="text"
            value={texts[question.id] ?? ""}
            disabled={disabled}
            onChange={(event) =>
              setTexts((current) => ({ ...current, [question.id]: event.target.value }))
            }
          />
        </div>
      ))}
      {problem !== "" && <p className="error">{problem}</p>}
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
