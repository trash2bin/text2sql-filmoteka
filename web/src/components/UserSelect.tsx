interface Props {
  value: number;
  options: number[];
  onChange: (userId: number) => void;
}

export function UserSelect({ value, options, onChange }: Props) {
  const list = options.length > 0 ? options : [value];

  return (
    <div className="user-select">
      <label htmlFor="user">пользователь</label>
      <select
        id="user"
        value={value}
        onChange={(event) => onChange(Number(event.target.value))}
      >
        {list.map((id) => (
          <option key={id} value={id}>
            viewer_{id}
          </option>
        ))}
      </select>
    </div>
  );
}
