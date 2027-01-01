// What namespace-of-a-module.ts reads through the namespace of this module.
export class ShopItem {
  public readonly inner: ShopItem | undefined;

  public constructor(inner: ShopItem | undefined) {
    this.inner = inner;
  }
}

export const firstShopItem: ShopItem = new ShopItem(new ShopItem(undefined));

export function shopDepth(item: ShopItem): number {
  return item.inner === undefined ? 1 : 1 + shopDepth(item.inner);
}
