import type { NonEmptyString } from "@easter-proven-ts/types";

export function address(): NonEmptyString {
  return import.meta.url;
}
