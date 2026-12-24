import type { NonEmptyString } from "@easter-proven-ts/types";

export function first(): NonEmptyString {
  return "tea"[Symbol.iterator]().next().value ?? "none";
}
