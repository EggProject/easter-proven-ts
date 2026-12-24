import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Money {
  [Symbol.toPrimitive](): number;
}
export function converted(money: Money): PositiveOrZeroNumber {
  return Number(money);
}
