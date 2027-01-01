// No call in the program gives a function the list of the module that it fills or reads.
// Another program finds the lists in lists and can do it, and the emitted code stops the
// loop then.
const stored: number[] = [1];
const seen = new Set<number>([1]);
const priced = new Map<number, number>([[1, 1]]);
export const lists: { readonly held: unknown } = { held: { stored, seen, priced } };

export function storeAll(values: readonly number[]): void {
  for (const value of values) {
    stored.push(value);
  }
}

export function storeByIndex(values: readonly number[]): void {
  for (let index = 0; index < values.length; index++) {
    stored.push(index);
  }
}

export function storeNext(values: ReadonlySet<number>): void {
  for (const value of values) {
    seen.add(value + 1);
  }
}

export function storeEach(values: ReadonlySet<number>): void {
  values.forEach((value: number): void => {
    seen.add(value + 1);
  });
}

export function storeKeys(values: ReadonlyMap<number, number>): void {
  for (const [key] of values) {
    priced.set(key + 1, 1);
  }
}

export function fill(target: number[]): void {
  for (const value of stored) {
    target.push(value);
  }
}
