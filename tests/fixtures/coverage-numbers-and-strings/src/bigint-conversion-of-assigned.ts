import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changedInCallbackWrong(value: bigint, added: readonly bigint[]): PositiveOrZeroNumber {
  const before = Number(value);
  added.forEach((item: bigint): void => {
    value += item;
  });
  return Number.isFinite(before) && Number(value) === before ? 1 : -1;
}

export function changedByPatternWrong(value: bigint): PositiveOrZeroNumber {
  const before = Number(value);
  [value] = [value + 1n];
  return Number.isFinite(before) && Number(value) === before ? 1 : -1;
}
