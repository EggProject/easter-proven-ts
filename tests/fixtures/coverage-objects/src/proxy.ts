import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function proxied(item: Item): PositiveOrZeroNumber {
  const view: Item = new Proxy(item, {});
  return view.price;
}
