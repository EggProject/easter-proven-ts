export function* step(): Generator<number, void, number | undefined> {
  while (true) {
    try {
      if (Number("1") === 1) {
        throw new Error("no");
      }
      yield 1;
    } catch {}
  }
}
export function run(): number {
  for (const value of step()) {
    return value;
  }
  return 0;
}
