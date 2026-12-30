function partsOf(row: number): number[] {
  return [row, row];
}
function* twice(row: number): Generator<number> {
  yield row;
  yield row;
}
function all(rows: ReadonlySet<number>): number {
  return (
    [...rows.values().flatMap(partsOf)].length +
    [...rows.values().flatMap(twice)].length +
    [...rows.values().map(partsOf)].length
  );
}
console.log(all(new Set([1, 2])));

export {};
