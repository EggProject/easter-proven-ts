import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// A list of this class has elements without an end.
export class Endless extends Array<number> {
  override *[Symbol.iterator](): ArrayIterator<number> {
    for (;;) {
      yield 1;
    }
  }
}

// Nothing says whether the caller gives an Endless.
export function everyElement(values: readonly number[]): PositiveOrZeroNumber {
  for (const value of values) {
    if (value === 2) {
      return 2;
    }
  }
  return 1;
}

export function everyIndex(values: readonly number[]): PositiveOrZeroNumber {
  for (let index = 0; index < values.length; index++) {}
  return 1;
}

export function ownElements(): PositiveOrZeroNumber {
  const values: number[] = [1, 2];
  for (const value of values) {
    void value;
  }
  return 1;
}

export function characters(text: string): PositiveOrZeroNumber {
  for (const character of text) {
    void character;
  }
  return 1;
}
