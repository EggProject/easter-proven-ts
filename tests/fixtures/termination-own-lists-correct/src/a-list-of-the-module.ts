// A function puts the elements of its parameter into a list of the module, and no call
// in the program gives it this list.
const stored: number[] = [];
const seen = new Set<number>([1]);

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

export function storeEach(values: readonly number[]): void {
  values.forEach((value: number): void => {
    stored.push(value);
  });
}

export function storeNext(values: ReadonlySet<number>): void {
  for (const value of values) {
    seen.add(value + 1);
  }
}

export function fill(target: number[]): void {
  for (const value of stored) {
    target.push(value);
  }
}

export function use(): number {
  const own: number[] = [2];
  storeAll([1]);
  storeAll(own);
  storeByIndex(own);
  storeEach(own);
  storeNext(new Set([1]));
  fill(own);
  return stored.length + seen.size;
}
