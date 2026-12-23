import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export namespace Pricing {
  export function total(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return amount + 1;
  }

  export function totalWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return amount - 1;
  }
}
