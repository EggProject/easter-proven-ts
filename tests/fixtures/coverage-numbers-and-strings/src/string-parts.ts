import type { NonEmptyString } from "@easter-proven-ts/types";

export function part(): NonEmptyString {
  return "tea".substring(0, 1);
}
export function trimmedStart(): NonEmptyString {
  return " tea".trimStart();
}
export function trimmedEnd(): NonEmptyString {
  return "tea ".trimEnd();
}
