import type { Decision } from "../api";

interface Props {
  decision: Decision;
}

const labels: Record<Decision, string> = {
  allowed: "ответ",
  answered: "без запроса",
  refused: "отказ",
};

const classes: Record<Decision, string> = {
  allowed: "badge-ok",
  answered: "badge-ok",
  refused: "badge-refused",
};

export function Badge({ decision }: Props) {
  return <span className={`badge ${classes[decision]}`}>{labels[decision]}</span>;
}
