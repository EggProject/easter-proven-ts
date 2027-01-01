import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function ofAnIndexSignature(item: Item, prices: { readonly [name: string]: number }): void {
  if (prices["tea"] === undefined) {
    item.price = -1;
  }
}
export function ofObjectFromEntries(item: Item): void {
  const prices = Object.fromEntries([["milk", 1]]);
  if (prices["tea"] === undefined) {
    item.price = -1;
  }
}
export function ofSplitThroughThePattern(item: Item, text: string): void {
  const parts = /(a)?,/u[Symbol.split](text);
  if (parts.length > 2 && parts[1] === undefined) {
    item.price = -1;
  }
}
export function ofSplitFlattened(item: Item, text: string): void {
  const parts = [text.split(/(a)?,/u)].flat();
  if (parts.length > 2 && parts[1] === undefined) {
    item.price = -1;
  }
}
export function ofSplitCopiedByFrom(item: Item, text: string): void {
  const parts = Array.from(text.split(/(a)?,/u));
  if (parts.length > 2 && parts[1] === undefined) {
    item.price = -1;
  }
}
export function ofSplitEntries(item: Item, text: string): void {
  for (const [, part] of text.split(/(a)?,/u).entries()) {
    if (part === undefined) {
      item.price = -1;
    }
  }
}
export function ofAShortenedSource(item: Item, prices: number[]): void {
  const copy = prices.map((price: number): number => (prices.length = 0) + 1);
  if (copy.length > 1 && copy[1] === undefined) {
    item.price = -1;
  }
}
