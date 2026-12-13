import { useState } from "react";
import type { FormEvent, RefObject } from "react";

interface Props {
  disabled: boolean;
  onAsk: (question: string) => void;
  /** панель ставит курсор в поле, когда открывается */
  inputRef?: RefObject<HTMLInputElement | null>;
}

export function AskForm({ disabled, onAsk, inputRef }: Props) {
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
          ref={inputRef}
          type="text"
          aria-label="вопрос"
          value={text}
          autoComplete="off"
          placeholder="покажи фильмы 2010 года"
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
