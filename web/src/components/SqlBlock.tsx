interface Props {
  sql: string;
}

export function SqlBlock({ sql }: Props) {
  if (sql.trim() === "") {
    return null;
  }
  return (
    <details className="sql">
      <summary>SQL</summary>
      <pre>{sql}</pre>
    </details>
  );
}
