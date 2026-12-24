import type { NonEmptyString } from "@easter-proven-ts/types";

export function printed(value: boolean): NonEmptyString {
  return value.toString();
}
