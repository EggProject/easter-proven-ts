export function* step(): Generator<number, void, number | undefined> {
  while (true) {
    try {
      yield 1;
      throw new Error("no");
    } catch {}
  }
}
export function run(): number {
  for (const value of step()) {
    return value;
  }
  return 0;
}
