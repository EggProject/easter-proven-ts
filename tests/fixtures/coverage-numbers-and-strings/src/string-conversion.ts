import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function text(price: PositiveOrZeroNumber): NonEmptyString {
  return String(price);
}
