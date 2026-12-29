function* ones(): Generator<number, void> {
  yield 1;
}
const name = "toArray";
export const all = (): number[] => ones()[name]();
