import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Counter { total: number; readonly name: string }
export function objectSum(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const counter: Counter = { total: 0, name: "a" };
  for (const value of values) {
    counter.total = Math.max(counter.total, value);
  }
  return counter.total;
}
export function objectSumWrong(values: readonly number[]): PositiveOrZeroNumber {
  const counter: Counter = { total: 0, name: "a" };
  for (const value of values) {
    counter.total = Math.min(counter.total, value);
  }
  return counter.total;
}
export function objectCount(values: readonly number[]): PositiveOrZeroNumber {
  const counter = { total: 0, other: 1 };
  for (const value of values) {
    if (value > 0) { counter.total += 1; }
  }
  return counter.total + counter.other;
}
export function objectCountWrong(values: readonly number[]): PositiveOrZeroNumber {
  const counter = { total: 0, other: 1 };
  for (const value of values) {
    if (value > 0) { counter.total -= 1; }
  }
  return counter.total;
}
