import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Fixed {
  readonly kind: "fixed";
  readonly amount: PositiveOrZeroNumber;
}
interface Free {
  readonly kind: "free";
}
export function amountOf(price: Fixed | Free): PositiveOrZeroNumber {
  return price.kind === "fixed" ? price.amount : 0;
}
export function fixedWrong(): Fixed | Free {
  return { amount: -1, kind: "fixed" };
}
