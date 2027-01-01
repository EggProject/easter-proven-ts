// Behind map and flatMap the variable is another value than the element that is read.
export function behindMap(): void {
  const all = new Set<number>([1]);
  for (const value of all.values().map((one: number): number => one + 1)) {
    all.add(value);
  }
}

export function behindMapInConstant(): void {
  const all = new Set<number>([1]);
  const read = all.values().map((one: number): number => one + 1);
  for (const value of read) {
    all.add(value);
  }
}

export function behindFlatMap(): void {
  const all = new Set<number>([1]);
  for (const value of all.values().flatMap((one: number): number[] => [one + 1])) {
    all.add(value);
  }
}

export function behindFrom(): void {
  const all = new Set<number>([1]);
  for (const value of Iterator.from(all).map((one: number): number => one + 1)) {
    all.add(value);
  }
}

function* naturals(): Generator<number, void> {
  let value = 0;
  while (true) {
    value = (value + 1) % 10;
    yield value;
  }
}

// The reader takes every element that the function of flatMap gives.
export function flatMapToNaturals(): number[] {
  return [1]
    .values()
    .flatMap((): Generator<number, void> => naturals())
    .toArray();
}

// The iterator runs its function at each step.
export function stepsOfIterator(): number {
  const all = new Set<number>([1]);
  const steps = [1, 2, 3].values().map((value: number): number => {
    all.add(all.size + 1);
    return value;
  });
  let last = 0;
  for (const value of all) {
    last = value + (steps.next().value ?? 0);
  }
  return last;
}
