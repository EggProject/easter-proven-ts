import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

const moduleCart: Cart = { items: [] };
const moduleItem: Item = { price: 1 };

function run(item: Item, callback: () => number): number {
  item.price = 0;
  return callback();
}

function addItem(cart: Cart, item: Item): void {
  cart.items.push(item);
}

export function callbackReadsAnotherItem(item: Item, other: Item): number {
  return run(item, (): number => other.price);
}

export function callbackReadsTheChangedItem(item: Item): number {
  return run(item, (): number => item.price);
}

export function addedToTheModule(price: PositiveOrZeroNumber): void {
  addItem(moduleCart, { price });
}

export function usedAfterItWasAddedToTheModule(): number {
  const item: Item = { price: 1 };
  addItem(moduleCart, item);
  return item.price;
}

export function capturedLater(): void {
  setTimeout((): void => {
    moduleItem.price = 2;
  }, 0);
}

export async function copied(prices: Promise<number>[]): Promise<number[]> {
  return await Array.fromAsync(prices);
}
