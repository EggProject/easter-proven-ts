export function* g(p: [number?]): Generator<number, void> {
  let a: unknown;
  for (;;) {
    [a = yield 1] = p;
  }
}
