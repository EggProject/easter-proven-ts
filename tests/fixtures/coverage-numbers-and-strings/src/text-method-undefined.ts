import type { NonEmptyString } from "@easter-proven-ts/types";

export function initialOfFirstWrong(names: readonly NonEmptyString[]): NonEmptyString {
  return names[0].slice(0, 1);
}
