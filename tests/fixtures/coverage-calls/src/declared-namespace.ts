import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare namespace Shop {
  function lowest(): PositiveOrZeroNumber;
}

export function ofNamespace(): number {
  const price: PositiveOrZeroNumber = Shop.lowest();
  return price;
}
