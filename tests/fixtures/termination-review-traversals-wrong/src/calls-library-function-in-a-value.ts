function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
const collect: (items: Iterable<number>) => number[] = Array.from;
export const all = (): number[] => collect(ones());
