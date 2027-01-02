import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lastByALoop(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let last = 0;
  for (const price of prices) {
    last = price;
  }
  const tail = prices[prices.length - 1];
  if (tail === undefined) {
    return 0;
  }
  return last === tail ? 0 : -1;
}

export function sums(): readonly number[] {
  const added: number[] = [];
  let index = 0;
  for (const value of [...[1, 1, 1], -3]) {
    const sum: PositiveOrZeroNumber = value + index;
    added.push(sum);
    index = index + 1;
  }
  return added;
}

export function lastByALoopWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let last = 0;
  for (const price of prices) {
    if (price > 3) {
      last = price;
    }
  }
  const tail = prices[prices.length - 1];
  if (tail === undefined) {
    return 0;
  }
  return last === tail ? 0 : -1;
}

export function lastName(names: readonly string[]): PositiveOrZeroNumber {
  let last = "";
  names.forEach((name: string): void => {
    last = name;
  });
  const tail = names[names.length - 1];
  if (tail === undefined) {
    return 0;
  }
  return last === tail ? 0 : -1;
}

export function firstNameWrong(names: readonly string[]): PositiveOrZeroNumber {
  let last = "";
  for (const name of names) {
    last = name;
  }
  const first = names[0];
  if (first === undefined) {
    return 0;
  }
  return last === first ? 0 : -1;
}

export function sumsWrong(): readonly number[] {
  const added: number[] = [];
  let index = 0;
  for (const value of [...[1, 1, 1], -4]) {
    const sum: PositiveOrZeroNumber = value + index;
    added.push(sum);
    index = index + 1;
  }
  return added;
}
