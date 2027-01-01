// Another program can pass an object whose setter or getter adds to the value that a
// loop reads. The proof cannot see it, so the emitted code counts the rounds and stops
// the loop with an error (issue #40).

interface Counts {
  count: number;
}

export function countIn(from: ReadonlySet<number>, counter: Counts): void {
  for (const value of from) {
    counter.count = value;
  }
}

export function countInList(from: readonly number[], counter: Counts): void {
  for (const value of from) counter.count = value;
}

export function countEntries(from: readonly number[], counter: Counts): void {
  for (const [index] of from.entries()) {
    counter.count = index;
  }
}

export function countPairs(from: readonly number[], counter: Counts): void {
  outer: for (const value of from) {
    for (const other of from) {
      counter.count = other;
      if (other === value) {
        continue outer;
      }
    }
  }
}

export function countItems(
  order: { readonly items: readonly number[] },
  counter: Counts,
): void {
  for (const value of order.items) {
    counter.count = value;
  }
}

export function countOrNone(
  from: readonly number[] | undefined,
  counter: Counts,
): void {
  for (const value of from ?? []) {
    counter.count = value;
  }
}

export function lastPrice(
  items: readonly { readonly price: number }[],
): number {
  let last = 0;
  for (const item of items) {
    last = item.price;
  }
  return last;
}

export const shared: number[] = [1, 2];

export function countShared(counter: Counts): void {
  for (const value of shared) {
    counter.count = value;
  }
}

// The type of step says number, and the value can be an object with a valueOf.
export function sumWith(from: readonly number[], step: unknown): number {
  const width = step as number;
  let sum = 0;
  for (const value of from) {
    sum = value + width;
  }
  return sum;
}

// A method of a list of another program can give a list that this program holds too.
export function countPositive(from: readonly number[], counter: Counts): void {
  for (const value of from.filter((item: number): boolean => item > 0)) {
    counter.count = value;
  }
}
