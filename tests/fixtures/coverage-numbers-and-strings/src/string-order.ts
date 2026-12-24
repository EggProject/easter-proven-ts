import type { NonEmptyString } from "@easter-proven-ts/types";

export function label(name: string): NonEmptyString {
  return name > "a" ? name : "a";
}
