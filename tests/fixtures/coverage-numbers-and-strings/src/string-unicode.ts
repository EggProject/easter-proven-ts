import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function normalized(): NonEmptyString {
  return "tea".normalize() + "tea".toWellFormed() + "tea".toString() + "tea".valueOf();
}
export function formed(): PositiveOrZeroNumber {
  return "tea".isWellFormed() ? 1 : -1;
}
export function compared(): PositiveOrZeroNumber {
  return "tea".localeCompare("tea");
}
