// The wrong twins of the correct fixture: each walk can go through a value that holds itself.
import "./namespace-market-writes";
import * as market from "./namespace-market";

// Its body is not visible, so it can put another class into the module.
declare function replaceParts(shop: object): void;

export function ringOfTheModule(): number {
  return market.parts.shopDepth(new market.parts.ShopRing());
}

export function movedModule(): number {
  return market.parts.shopDepth(new market.moved.ShopPlain());
}

export function givenModule(): number {
  replaceParts(market.given);
  return market.parts.shopDepth(new market.given.ShopSingle());
}

// The module of given has a second name.
export function givenUnderAnotherName(): number {
  return market.parts.shopDepth(new market.handed.ShopSingle());
}

// Nobody writes here: it has no message, so those above come from the writes.
export function unchangedModule(): number {
  return market.parts.shopDepth(new market.parts.ShopSingle());
}
