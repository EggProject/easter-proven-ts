import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The caller holds the same list under another name.
export function callbackPushes(values: readonly number[], store: (value: number) => void): PositiveOrZeroNumber {
  for (const value of values) {
    store(value);
  }
  return 1;
}

export function sameListTwice(values: readonly number[], target: number[]): PositiveOrZeroNumber {
  for (const value of values) {
    target.push(value);
  }
  return 1;
}

export function pushAfterAwait(values: readonly number[]): Promise<PositiveOrZeroNumber> {
  return (async (): Promise<PositiveOrZeroNumber> => {
    for (const value of values) {
      await Promise.resolve(value);
    }
    return 1;
  })();
}

const shared: number[] = [1];

function addToShared(): void {
  shared.push(1);
}

export function calledFunctionPushes(): PositiveOrZeroNumber {
  for (const value of shared) {
    addToShared();
  }
  return 1;
}

export function parameterOfShared(values: readonly number[]): PositiveOrZeroNumber {
  for (const value of values) {
    addToShared();
  }
  return 1;
}

interface Holder {
  readonly list: number[];
}

export function fieldHoldsParameter(values: readonly number[], holder: Holder): PositiveOrZeroNumber {
  for (const value of values) {
    holder.list.push(value);
  }
  return 1;
}

export function namesListAgain(values: number[]): PositiveOrZeroNumber {
  const again = values;
  for (const value of values) {
    again.push(value);
  }
  return 1;
}

export function pushesIntoGivenList(values: number[]): PositiveOrZeroNumber {
  const own: number[] = [1];
  const chosen = values.length > 3 ? values : own;
  for (const value of values) {
    chosen.push(value);
  }
  return 1;
}

export function fieldGetter(values: readonly number[], source: { readonly next: number }): PositiveOrZeroNumber {
  for (const value of values) {
    void source.next;
  }
  return 1;
}

class Counter {
  readonly #values: number[];

  constructor(values: number[]) {
    this.#values = [...values];
  }

  get next(): number {
    this.#values.push(1);
    return this.#values.length;
  }

  walk(): PositiveOrZeroNumber {
    for (const value of this.#values) {
      void this.next;
    }
    return 1;
  }
}

export function walks(values: number[]): PositiveOrZeroNumber {
  return new Counter(values).walk();
}
