function* endless(row: number): Generator<number> {
  while (true) {
    yield row;
  }
}
function all(rows: ReadonlySet<number>): number[] {
  return [...rows.values().flatMap(endless)];
}
all(new Set([1]));

export {};
