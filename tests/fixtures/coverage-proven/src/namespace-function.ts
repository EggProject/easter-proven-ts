import type { NonNegative } from "@easter-proven-ts/types";

export namespace Pricing {
  export function total(amount: NonNegative): NonNegative {
    return amount + 1;
  }

  export function totalWrong(amount: NonNegative): NonNegative {
    return amount - 1;
  }
}
