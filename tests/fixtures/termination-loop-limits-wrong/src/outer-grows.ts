export function outerGrows(rows: (number[] | Set<number>)[]): number {
  let count = 0;
  for (const row of rows) {
    for (const value of row) {
      rows.push([value]);
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown => outerGrows([[1]]);
