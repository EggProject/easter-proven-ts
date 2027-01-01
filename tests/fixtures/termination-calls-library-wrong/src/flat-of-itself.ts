export function f(): number {
  const rows: unknown[] = [];
  rows.push(rows);
  return rows.flat(Infinity).length;
}
