// The call stands in a clause of switch.
export function* g(go: number): Generator<number, number> {
  switch (go) {
    case yield* g(go):
      break;
  }
  yield 1;
  return 1;
}
