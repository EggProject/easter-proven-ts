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
export function ofAnOptionalRow(item: Item, rows: readonly (readonly number[])[]): void {
  if (rows[0]?.[5] === undefined) {
    item.price = -1;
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
