// The library reads the values here, so the emitted code gives it an iterator, or a
// callback, that counts.

interface Counts {
  readonly count: number;
}

export function lastCount(
  from: ReadonlyMap<number, number>,
  counter: Counts,
): number {
  let last = 0;
  from.forEach((value: number): void => {
    last = value + counter.count;
  });
  return last;
}

export function prices(from: readonly { readonly price: number }[]): number[] {
  return Array.from(
    from,
    (item: { readonly price: number }): number => item.price,
  );
}

export function counts(from: ReadonlySet<number>, counter: Counts): number[] {
  return from
    .values()
    .map((value: number): number => value + counter.count)
    .toArray();
}

function* passed(from: ReadonlySet<number>): Generator<number, void, unknown> {
  yield* from;
}

function* each(from: ReadonlySet<number>): Generator<number, void, unknown> {
  for (const value of from) {
    yield value;
  }
}

export function lastPassed(from: ReadonlySet<number>, counter: Counts): number {
  let last = 0;
  for (const value of passed(from)) {
    last = value + counter.count;
  }
  return last;
}

export function lastEach(from: ReadonlySet<number>, counter: Counts): number {
  let last = 0;
  for (const value of each(from)) {
    last = value + counter.count;
  }
  return last;
}
