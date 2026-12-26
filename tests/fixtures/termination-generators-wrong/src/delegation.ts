function* numbers(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}

function* passesOn(): Generator<number, void> {
  yield* numbers();
}

export const spreadOfDelegation = (): number[] => [...passesOn()];

// One step of each of these is a recursion.
export function* startsItself(): Generator<number, void> {
  yield* startsItself();
}

export function* readsItself(): Generator<number, void> {
  for (const value of readsItself()) {
    yield value;
  }
}

export function* startsOther(): Generator<number, void> {
  yield* startsFirst();
  yield 1;
}

export function* startsFirst(): Generator<number, void> {
  yield* startsOther();
}
