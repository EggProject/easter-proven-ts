// What namespace-of-a-module.ts reads through the namespace of this module. An object of ShopRing holds itself, and namespace-writes.ts puts other values in the place of writtenItem and WrittenItem.
export interface ShopPart {
  readonly inner: ShopPart | undefined;
}

export class ShopRing implements ShopPart {
  public readonly inner: ShopPart | undefined;

  public constructor() {
    this.inner = this;
  }
}

export class WrittenItem implements ShopPart {
  public readonly inner: ShopPart | undefined = undefined;
}

export class ShopPlain implements ShopPart {
  public readonly inner: ShopPart | undefined = undefined;
}

export class ShopSingle implements ShopPart {
  public readonly inner: ShopPart | undefined = undefined;
}

export const writtenItem: ShopPart = { inner: undefined };

export function shopDepth(item: ShopPart): number {
  return item.inner === undefined ? 1 : 1 + shopDepth(item.inner);
}
