// The wrong twins of the correct fixture: each walk goes through a value that holds itself.
import "./namespace-writes";
import * as shop from "./namespace-shop";

export function ringOfTheModule(): number {
  return shop.shopDepth(new shop.ShopRing());
}

export function writtenClass(): number {
  return shop.shopDepth(new shop.WrittenItem());
}

export function writtenConstant(): number {
  return shop.shopDepth(shop.writtenItem);
}
