import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const lowestPrice: PositiveOrZeroNumber = 1;
export function lowest(): typeof lowestPrice {
  return 1;
}

export function lowestWrong(): typeof lowestPrice {
  return -1;
}
