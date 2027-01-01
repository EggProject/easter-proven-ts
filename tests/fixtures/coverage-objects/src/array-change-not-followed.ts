import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function splicedByCount(count: number): PositiveOrZeroNumber {
  const list: number[] = [1, 5];
  list.splice(0, count);
  return 2 - list.length;
}
export function splicedByCountWrong(count: number): PositiveOrZeroNumber {
  const list: number[] = [1, 5];
  list.splice(0, count);
  return 1 - list.length;
}
export function spreadPushed(values: readonly number[]): PositiveOrZeroNumber {
  const list: number[] = [];
  list.push(...values);
  return values.length - list.length;
}
export function spreadPushedWrong(values: readonly number[]): PositiveOrZeroNumber {
  const list: number[] = [1];
  list.push(...values);
  return values.length - list.length;
}
