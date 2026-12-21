import type { NonEmptyString } from "@easter-proven-ts/types";

export function initial(name: NonEmptyString): NonEmptyString {
  return name.slice(0, 1);
}
