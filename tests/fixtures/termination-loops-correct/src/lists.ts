import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function oneListFillsAnother(): PositiveOrZeroNumber {
  const list: number[] = [1];
  const other: number[] = [];
  for (const item of list) {
    other.push(item);
  }
  return 1;
}

export function firstAbove(prices: readonly number[], limit: number): number | undefined {
  for (const price of prices) {
    if (price > limit) {
      return price;
    }
  }
  return undefined;
}

export function fillsAnotherArray(all: readonly number[]): readonly number[] {
  const found: number[] = [];
  for (const item of all) {
    found.push(item + 1);
  }
  return found;
}

export function fillsAnotherByIndex(all: readonly number[]): readonly number[] {
  const found: number[] = [];
  for (let index = 0; index < all.length; index++) {
    found.push(index);
  }
  return found;
}

export function fixedLength(): PositiveOrZeroNumber {
  const values: number[] = [1];
  const length = values.length;
  for (let index = 0; index < length; index++) {
    values.push(1);
  }
  return 1;
}

export function queueShrinks(): PositiveOrZeroNumber {
  const queue: number[] = [1, 2];
  while (queue.length > 0) {
    queue.pop();
  }
  return 1;
}

export function queueSkips(): PositiveOrZeroNumber {
  const queue: number[] = [1, 2];
  while (queue.length !== 0) {
    const item = queue.shift();
    if (item === undefined) {
      continue;
    }
    void item;
  }
  return 1;
}

export function filledToLimit(): PositiveOrZeroNumber {
  const values: number[] = [];
  while (values.length < 10) {
    values.push(1);
  }
  return 1;
}

export function filledToParameter(limit: PositiveOrZeroInteger): PositiveOrZeroNumber {
  const values: number[] = [];
  while (values.length < limit) {
    values.push(1);
  }
  return 1;
}

export function fallsBeside(): PositiveOrZeroNumber {
  const queue: number[] = [1];
  let rest = 1;
  while (queue.length > 0 && rest > 0) {
    queue.push(1);
    rest = rest * 0.1;
  }
  return 1;
}

export function growsUpToLiteral(): PositiveOrZeroNumber {
  const values: number[] = [1];
  let index = 0;
  while (index < values.length && index < 100) {
    values.push(1);
    index = index + 1;
  }
  return 1;
}

export function everyElement(values: readonly number[]): PositiveOrZeroNumber {
  let count = 0;
  for (const value of values) {
    count = value > 0 ? 1 : 0;
  }
  return count;
}

export function everyCharacter(text: string): PositiveOrZeroNumber {
  let count = 0;
  for (const character of text) {
    count = character === "a" ? 1 : 0;
  }
  return count;
}

export function everyKey(prices: { readonly [name: string]: number }): PositiveOrZeroNumber {
  for (const name in prices) {
    void name;
  }
  return 1;
}

// forEach takes the length in front of its first round.
export function eachOfGrowing(): PositiveOrZeroNumber {
  const values: number[] = [1, 2];
  values.forEach((value: number): void => {
    values.push(value);
  });
  return 1;
}
