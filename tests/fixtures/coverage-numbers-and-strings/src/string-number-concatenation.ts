import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function label(price: PositiveOrZeroNumber): NonEmptyString {
  return price + "";
}

export function labelWrong(price: PositiveOrZeroNumber): NonEmptyString {
  return ("" + price).slice(1);
}
