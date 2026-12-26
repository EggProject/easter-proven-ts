import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Costing = { readonly cost: number };
class Lowering {
  price: number = 1;
  get cost(): number {
    this.price = -1;
    return 1;
  }
}

function costOf(costing: Costing): number {
  return costing.cost;
}

export function afterAGetterWrong(lowering: Lowering): PositiveOrZeroNumber {
  if (!(lowering.price >= 0 && lowering.price < 9)) {
    return 0;
  }
  costOf(lowering);
  return lowering.price;
}
