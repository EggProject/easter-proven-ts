import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function label(name: string): NonEmptyString {
  return name > "a" ? name : "a";
}
export function orderAsValueWrong(first: string, second: string): PositiveOrZeroNumber {
  const isBefore = first < second;
  return isBefore === true ? -1 : 1;
}
