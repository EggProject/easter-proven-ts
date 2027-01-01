// A class and a constant behind import * as are the ones of the module, as with an import by their names.
import * as shop from "./namespace-shop";
import { ShopItem, firstShopItem, shopDepth } from "./namespace-shop";

class OwnItem extends shop.ShopItem {
  public constructor() {
    super(new shop.ShopItem(undefined));
  }
}

export function probe(): number[] {
  return [
    shop.shopDepth(new shop.ShopItem(new shop.ShopItem(undefined))),
    shopDepth(new ShopItem(undefined)),
    shop.shopDepth(shop.firstShopItem),
    shopDepth(firstShopItem),
    shop.shopDepth(new OwnItem()),
  ];
}
