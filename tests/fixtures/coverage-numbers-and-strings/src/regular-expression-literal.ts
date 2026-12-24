import type { NonEmptyString } from "@easter-proven-ts/types";

export function matched(name: string): NonEmptyString {
  return /a/u.test(name) ? name : "a";
}
