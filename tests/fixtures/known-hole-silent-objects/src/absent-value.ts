import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function ofARecord(item: Item, prices: Record<string, number>): void {
  if (prices["tea"] === undefined) {
    item.price = -1;
  }
}
export function ofAnIndexSignature(item: Item, prices: { readonly [name: string]: number }): void {
  if (prices["tea"] === undefined) {
    item.price = -1;
  }
}
export function ofText(item: Item, text: string): void {
  if (text[3] === undefined) {
    item.price = -1;
  }
}
export function ofATypedArray(item: Item, cells: Uint8Array): void {
  if (cells[5] === undefined) {
    item.price = -1;
  }
}
export function ofAnArrayPattern(item: Item, prices: readonly number[]): void {
  const [first] = prices;
  if (first === undefined) {
    item.price = -1;
  }
}
export function ofAMatch(item: Item, text: string): void {
  const found = /(a)?/u.exec(text);
  if (found !== null && found[1] === undefined) {
    item.price = -1;
  }
}
export function ofALiteral(item: Item): void {
  const prices: number[] = [1];
  if (prices[5] === undefined) {
    item.price = -1;
  }
}
export function ofACopy(item: Item, prices: readonly number[]): void {
  if ([...prices][0] === undefined) {
    item.price = -1;
  }
}
export function ofANewArray(item: Item): void {
  if (new Array<number>(3)[0] === undefined) {
    item.price = -1;
  }
}
export function ofObjectFromEntries(item: Item): void {
  const prices = Object.fromEntries([["milk", 1]]);
  if (prices["tea"] === undefined) {
    item.price = -1;
  }
}
export function ofSplitThroughCall(item: Item, text: string): void {
  const parts = String.prototype.split.call(text, /(a)?,/u);
  if (parts.length > 2 && parts[1] === undefined) {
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
export function ofSplitInABranch(item: Item, text: string): void {
  let parts = [""];
  if (text !== "") {
    parts = text.split(/(a)?,/u);
  }
  if (parts.length > 2 && parts[1] === undefined) {
    item.price = -1;
  }
}
export function ofSplitInALoop(item: Item, text: string): void {
  let parts = [""];
  for (const line of [text]) {
    parts = line.split(/(a)?,/u);
  }
  if (parts.length > 2 && parts[1] === undefined) {
    item.price = -1;
  }
}
export function ofSplitCloned(item: Item, text: string): void {
  const parts = structuredClone(text.split(/(a)?,/u));
  if (parts.length > 2 && parts[1] === undefined) {
    item.price = -1;
  }
}
export function ofSplitReturned(item: Item, text: string): void {
  const cut = (value: string): string[] => value.split(/(a)?,/u);
  const parts = cut(text);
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
const kept: readonly number[] = [1];
export function ofAModuleArray(item: Item): void {
  if (kept[5] === undefined) {
    item.price = -1;
  }
}
export function ofAnOptionalParameter(item: Item, prices?: readonly number[]): void {
  if (prices !== undefined && prices[5] === undefined) {
    item.price = -1;
  }
}
