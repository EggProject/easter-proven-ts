import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  readonly price: NonNegative;
}

export function proxied(item: Item): NonNegative {
  const view: Item = new Proxy(item, {});
  return view.price;
}
