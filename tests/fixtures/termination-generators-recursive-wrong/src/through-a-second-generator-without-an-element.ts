// Through a second generator without an element.
export function* a(): Generator<number, void> {
  yield* b();
  yield 1;
}
function* b(): Generator<number, void> {
  yield* a();
}
