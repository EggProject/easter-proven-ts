import type { NonEmptyString } from "@easter-proven-ts/types";

export function escaped(): NonEmptyString {
  return escape("tea");
}
export function unescaped(): NonEmptyString {
  return unescape("tea");
}
