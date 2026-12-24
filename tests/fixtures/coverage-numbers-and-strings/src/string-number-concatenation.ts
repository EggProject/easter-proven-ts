import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function label(price: PositiveOrZeroNumber): NonEmptyString {
  return price + "";
}
