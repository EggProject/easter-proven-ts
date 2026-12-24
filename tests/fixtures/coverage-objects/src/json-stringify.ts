import type { NonEmptyString } from "@easter-proven-ts/types";

export function printed(): NonEmptyString {
  return JSON.stringify({ price: 1 });
}
