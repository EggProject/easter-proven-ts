// Only another program reads these generators. Each step of them ends, and a loop that
// adds an element after each one that it gets belongs to the program that reads.

export function* every(values: readonly number[]): Generator<number, void> {
  for (const value of values) {
    yield value;
  }
}

export function* aboveOne(values: readonly number[]): Generator<number, void> {
  for (const value of values) {
    if (value !== 1) {
      yield value;
    }
  }
}

function* inner(values: readonly number[]): Generator<number, void> {
  for (const value of values) {
    if (value !== 1) {
      yield value;
    }
  }
}

export function* passedOn(values: readonly number[]): Generator<number, void> {
  yield* inner(values);
}

function* renamed(values: readonly number[]): Generator<number, void> {
  for (const value of values) {
    if (value !== 1) {
      yield value;
    }
  }
}
export { renamed as other };
