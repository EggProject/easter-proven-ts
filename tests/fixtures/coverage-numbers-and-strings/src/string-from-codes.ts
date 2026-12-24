import type { NonEmptyString } from "@easter-proven-ts/types";

export function made(): NonEmptyString {
  return String.fromCharCode(97) + String.fromCodePoint(97);
}
