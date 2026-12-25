import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function fromBigInt(value: bigint): PositiveOrZeroNumber {
  return Number(value);
}

export function fromBigIntGuarded(value: bigint): PositiveOrZeroInteger {
  const count = Number(value);
  return Number.isSafeInteger(count) && count >= 0 ? count : 0;
}
