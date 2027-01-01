function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
const name = "toArray";
export const all = (): number[] => ones()[name]();
