import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): NoInfer<PositiveOrZeroNumber> {
  return 1;
}

export function priceWrong(): NoInfer<PositiveOrZeroNumber> {
  return -1;
}
