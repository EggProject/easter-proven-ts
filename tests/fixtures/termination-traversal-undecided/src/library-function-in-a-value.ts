const from: (entries: Iterable<readonly [string, number]>) => object = Object.fromEntries;
function* pairs(): Generator<readonly [string, number], void> {
  yield ["a", 1];
}
export const all = (): object => from(pairs());
