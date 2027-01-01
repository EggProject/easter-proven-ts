export function runCalculatedFallbackCorrect(rows: readonly (readonly number[])[], row: number, given: readonly number[] | undefined): number {
  let count: number = 0;
  for (let index: number = 0; index < rows[row - 1 + 2]!.length; index += 1) { count = index; }
  for (let index: number = 0; index < (given || []).length; index += 1) { count = index; }
  for (let index: number = 0; index < (row === 1 ? given ?? [] : [1, 2]).length; index += 1) { count = index; }
  return count;
}
