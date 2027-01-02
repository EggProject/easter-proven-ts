import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The call of Object.assign writes fields that the prover does not name, but not of a counter.
export function failing(): never {
  throw Object.assign(new Error("not found"), { status: 404 });
}
export function keptField(values: readonly number[]): PositiveOrZeroNumber {
  const counter = { total: 0, other: 1 };
  for (const value of values) {
    if (value > 0) {
      counter.total = value;
    }
  }
  return counter.other;
}
export function keptFieldWrong(values: readonly number[]): PositiveOrZeroNumber {
  const counter = { total: 0, other: 1 };
  for (const value of values) {
    if (value > 0) {
      counter.other = -1;
    }
  }
  return counter.other;
}
