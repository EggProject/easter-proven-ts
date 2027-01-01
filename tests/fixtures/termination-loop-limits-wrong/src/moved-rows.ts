export function movedRows(rows: string[][]): number {
  let index = 0;
  while (index < (rows[0] ?? []).length) {
    index++;
    rows.fill([...(rows[1] ?? []), "a"]);
  }
  return index;
}
export const probe = (): unknown => movedRows([["a"], ["a"]]);
