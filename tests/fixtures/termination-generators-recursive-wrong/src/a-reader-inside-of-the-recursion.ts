// A reader inside of the recursion.
export function* g(): Generator<number, void> {
  yield 1;
  yield* k();
}
function* k(): Generator<number, void> {
  h();
  yield 2;
}
function h(): void {
  let last = 0;
  for (const value of g()) {
    last = value;
  }
}
