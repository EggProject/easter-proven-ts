// In a pattern, = gives a value only where the list has none. So none of these rounds takes an
// element, and none of these variables gets the value behind the =.
export function takenAsDefault(next: number): void {
  const waiting: number[] = [];
  let current: number | undefined = next;
  while (current !== undefined) {
    [current = waiting.shift()] = [current];
  }
}

export class Runner {
  readonly #waiting: number[] = [];

  public run(next: number): void {
    let current: number | undefined = next;
    while (current !== undefined) {
      [current = this.#waiting.shift()] = [current];
    }
  }
}

export function shorterAsDefault(start: number[]): void {
  let queue: number[] = start;
  while (queue.length > 0) {
    [queue = queue.slice(1)] = [queue];
  }
}

export function lengthAsDefault(values: number[]): void {
  let index: number = 0;
  while (index < values.length) {
    [values.length = 0] = [values.length + 1];
    index += 1;
  }
}

export function defaultInObject(box: { readonly last?: number }): number {
  const queue: number[] = [1];
  let last = 0;
  while (queue.length > 0) {
    ({ last = queue.pop() ?? 0 } = box);
  }
  return last === 0 ? 1 : 0;
}

export function indexAsDefault(): void {
  const keys: number[] = ["length"] as unknown as number[];
  const filled: number[] = [];
  let key: number = 0;
  [key = 0] = keys;
  while (filled.length < 3) {
    filled.push(1);
    filled[key] = 0;
  }
}

export function positionAsDefault(text: string, given: number[]): void {
  let at: number = text.indexOf("a");
  while (at !== -1) {
    [at = text.indexOf("a", at + 1)] = given;
  }
}

function fill(values: number[], given: number[][]): void {
  let list: number[] = [];
  [list = []] = given;
  for (const value of values) {
    list.push(value);
  }
}

export function newListAsDefault(): void {
  const one: number[] = [1];
  fill(one, [one]);
}
