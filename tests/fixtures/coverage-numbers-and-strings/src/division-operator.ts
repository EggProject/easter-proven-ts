import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function halved(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price / 2;
}
export function sharedWrong(price: PositiveOrZeroNumber, people: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price / people;
}
