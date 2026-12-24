import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function label(name: string): NonEmptyString {
  return name.length > 0 ? name : "none";
}
export function labelWrong(name: string): NonEmptyString {
  return name.length >= 0 ? name : "none";
}
export function missingCharacters(name: string): PositiveOrZeroNumber {
  return 10 > name.length ? 10 - name.length : 0;
}
export function missingCharactersWrong(name: string): PositiveOrZeroNumber {
  return 10 > name.length ? 8 - name.length : 0;
}
