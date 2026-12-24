import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function both(first: number, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Number.isFinite(first) && first >= 0 ? first : second;
}
export function either(first: number, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return !Number.isFinite(first) || first < 0 ? second : first;
}
export function eitherWrong(first: number, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Number.isFinite(first) || !(first >= 0) ? first : second;
}
