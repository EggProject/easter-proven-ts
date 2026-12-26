// No call in the program gives one list twice. Another program can do it, and the
// emitted code stops the loop then.

export function copy(values: readonly number[], target: number[]): void {
  for (const value of values) {
    target.push(value);
  }
}

export function copyByIndex(values: readonly number[], target: number[]): void {
  for (let index = 0; index < values.length; index++) {
    target.push(values[index] ?? 0);
  }
}

export function addNext(from: ReadonlySet<number>, target: Set<number>): void {
  for (const value of from) {
    target.add(value + 1);
  }
}

export function copied(values: readonly number[]): number {
  const all: number[] = [];
  copy(values, all);
  copyByIndex(values, all);
  return all.length;
}

function* read(all: ReadonlySet<number>): Generator<number, void, unknown> {
  for (const value of all) {
    yield value;
  }
}

export function addNextFromGenerator(
  from: Set<number>,
  target: Set<number>,
): void {
  for (const value of read(from)) {
    target.add(value + 1);
  }
}

function copyByName(values: readonly number[], target: number[]): void {
  for (const value of values) {
    target.push(value);
  }
}

export { copyByName };
