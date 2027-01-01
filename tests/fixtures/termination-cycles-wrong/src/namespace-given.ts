// What namespace-behind-a-namespace.ts gives to code that nobody sees.
import type { ShopPart } from "./namespace-shop";

export class ShopSingle implements ShopPart {
  public readonly inner: ShopPart | undefined = undefined;
}

export function shopDepth(item: ShopPart): number {
  return item.inner === undefined ? 1 : 1 + shopDepth(item.inner);
}
