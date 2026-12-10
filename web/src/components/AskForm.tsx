import { useState } from "react";
import type { FormEvent } from "react";

interface Props {
  disabled: boolean;
  onAsk: (question: string) => void;
}

export function AskForm({ disabled, onAsk }: Props) {
  const [text, setText] = useState("");

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const question = text.trim();
    if (question === "" || disabled) {
      return;
    }
    onAsk(question);
    setText("");
  }

  return (
    <form className="ask-form" onSubmit={submit}>
      <div className="ask-row">
        <input
          id="question"
          name="question"
          type="text"
          aria-label="вопрос"
          value={text}
          autoComplete="off"
          placeholder="покажи мои отзывы"
          onChange={(event) => setText(event.target.value)}
        />
        <button type="submit" disabled={disabled || text.trim() === ""}>
          Спросить
        </button>
      </div>
      {disabled && (
        <p className="pending" role="status">
          спрашиваю…
        </p>
      )}
    </form>
  );
}
