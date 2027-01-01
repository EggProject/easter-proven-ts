// A class and a constant behind export * as are the ones of the module, as behind import * as.
import * as market from "./namespace-market";

class OwnItem extends market.parts.ShopItem {
  public constructor() {
    super(new market.parts.ShopItem(undefined));
  }
}

export function probe(): number[] {
  return [
    market.parts.shopDepth(new market.parts.ShopItem(new market.parts.ShopItem(undefined))),
    market.parts.shopDepth(market.parts.firstShopItem),
    market.parts.shopDepth(new OwnItem()),
  ];
}
