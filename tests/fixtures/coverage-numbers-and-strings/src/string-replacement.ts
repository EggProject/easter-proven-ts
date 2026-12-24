import type { NonEmptyString } from "@easter-proven-ts/types";

export function replaced(): NonEmptyString {
  return "tea".replace("t", "s");
}
export function replacedAll(): NonEmptyString {
  return "tea".replaceAll("t", "s");
}
