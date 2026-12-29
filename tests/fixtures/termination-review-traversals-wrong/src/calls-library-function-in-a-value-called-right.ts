function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
const collect: (items: Iterable<number>) => IteratorObject<number, undefined, unknown> =
  Iterator.from as unknown as (
    items: Iterable<number>,
  ) => IteratorObject<number, undefined, unknown>;
const from: (entries: Iterable<readonly [string, number]>) => object = Object.fromEntries;
function* pairs(): Generator<readonly [string, number], void> {
  for (;;) {
    yield ["a", 1];
  }
}
export const all = (): object => from(pairs());
