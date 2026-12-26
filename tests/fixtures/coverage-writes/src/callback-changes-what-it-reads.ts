import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Counter {
  value: number;
}

export function secondCallWrong(counter: Counter): PositiveOrZeroNumber {
  if (counter.value !== 0) {
    return 0;
  }
  const counted = [1, 2].map((step: number): number => (counter.value += 1));
  return counted[1] === 1 ? 1 : -1;
}
export function everyCallWrong(counter: Counter): PositiveOrZeroNumber {
  if (counter.value !== 0) {
    return 0;
  }
  return [1, 2].every((step: number): boolean => (counter.value += 1) === 1)
    ? 1
    : -1;
}
export function unchanged(counter: Counter): PositiveOrZeroNumber {
  if (counter.value !== 0) {
    return 0;
  }
  const counted = [1, 1].map((step: number): number => counter.value + step);
  return counted[1] === 1 ? 1 : -1;
}
