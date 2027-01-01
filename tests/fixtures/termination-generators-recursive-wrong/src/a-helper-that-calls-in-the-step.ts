// A helper that calls in the step.
export function* g(): Generator<number, void> {
  yield 1;
  yield* g();
  helper();
}
function helper(): void {
  g().next();
  [...g()];
}
