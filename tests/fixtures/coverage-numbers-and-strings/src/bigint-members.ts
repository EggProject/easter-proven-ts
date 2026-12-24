import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function wrapped(value: bigint): PositiveOrZeroNumber {
  return BigInt.asUintN(8, value) >= 0n ? 1 : -1;
}
export function signed(): PositiveOrZeroNumber {
  return BigInt.asIntN(8, 1n) === 1n ? 1 : -1;
}
export function made(): NonEmptyString {
  return BigInt(5).toString() + BigInt(5).toLocaleString() + BigInt(5).valueOf().toString();
}
