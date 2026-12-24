import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function outer(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  function inner(fee: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return fee;
  }
  return inner(price);
}
export function outerWrong(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  function inner(fee: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return fee;
  }
  return inner(price - 1);
}
