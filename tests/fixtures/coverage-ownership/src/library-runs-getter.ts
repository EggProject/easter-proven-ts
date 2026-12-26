import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const stock = { left: 5 };

const loud = {
  get cost(): number {
    stock.left = 0;
    return 1;
  },
};

export function changedWrong(): PositiveOrZeroNumber {
  if (stock.left !== 5) {
    return 0;
  }
  structuredClone(loud);
  return stock.left - 5;
}
