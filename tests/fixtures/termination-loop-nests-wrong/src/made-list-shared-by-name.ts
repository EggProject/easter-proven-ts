export function madeListSharedByName(rows: string[][]): void {
  const names: string[] = ["a"];
  rows.push(names);
  for (const values of rows) {
    for (const value of values) {
      names.push(value);
    }
  }
}
export const probe = (): void => madeListSharedByName([["x"]]);
