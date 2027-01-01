function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export const all = (): number[] =>
  Array.from.call(Array, ones(), (x: unknown): unknown => x) as number[];
