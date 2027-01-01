import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function assertTrue(value: boolean): asserts value {
  if (!value) {
    throw new Error("false");
  }
}
export function price(value: number): PositiveOrZeroNumber {
  assertTrue(Number.isFinite(value) && value >= 0);
  return value;
}
export function assertTrueWrong(value: boolean): asserts value {
  if (value) {
    throw new Error("true");
  }
}
