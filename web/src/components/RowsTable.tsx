import { cellText, rowsWord } from "../format";

const MAX_ROWS = 20;

interface Props {
  columns: string[] | null;
  rows: unknown[][] | null;
}

export function RowsTable({ columns, rows }: Props) {
  if (columns === null || columns.length === 0) {
    return <p className="muted">столбцов нет</p>;
  }

  const all = rows ?? [];
  const shown = all.slice(0, MAX_ROWS);
  const hidden = all.length - shown.length;

  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            {columns.map((column, index) => (
              <th key={`${column}-${index}`} scope="col">
                {column}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {shown.map((row, rowIndex) => (
            <tr key={rowIndex}>
              {columns.map((column, columnIndex) => (
                <Cell key={`${column}-${columnIndex}`} value={row?.[columnIndex]} />
              ))}
            </tr>
          ))}
          {shown.length === 0 && (
            <tr>
              <td className="muted" colSpan={columns.length}>
                строк нет
              </td>
            </tr>
          )}
        </tbody>
      </table>
      {hidden > 0 && (
        <p className="more">
          ещё {hidden} {rowsWord(hidden)}
        </p>
      )}
    </div>
  );
}

function Cell({ value }: { value: unknown }) {
  if (value === null || value === undefined) {
    return <td className="cell-null">null</td>;
  }
  if (typeof value === "number") {
    return <td className="cell-num">{value}</td>;
  }
  return <td>{cellText(value)}</td>;
}
