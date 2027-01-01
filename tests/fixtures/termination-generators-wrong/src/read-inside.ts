// The program reads its own generators, so the generator and the loop that reads it are
// proven together. That another program can read them too changes nothing.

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

function* renamed(values: readonly number[]): Generator<number, void> {
  yield* values;
}
export { renamed as other };

export function readsEvery(): void {
  const all: number[] = [1];
  for (const value of every(all)) {
    all.push(value);
  }
}

export function readsSome(): void {
  const all: number[] = [2];
  for (const value of aboveOne(all)) {
    all.push(value);
  }
}

export function readsUnderAnotherName(): void {
  const all: number[] = [1];
  const make = every;
  for (const value of make(all)) {
    all.push(value);
  }
}

export function readsInACallback(): void {
  const all: number[] = [1];
  Array.from(renamed(all), (value: number): number => all.push(value));
}

export function readsByHand(): void {
  const all: number[] = [1];
  const steps = every(all);
  let step = steps.next();
  while (step.done !== true) {
    all.push(step.value);
    step = steps.next();
  }
}
