import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Every function is proven only because the value a Promise<T> resolves to is
// proven against T, and await gives the resolved type of a project callee.

type Item = { readonly name: string; readonly price: PositiveOrZeroNumber };

async function lookupPrice(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return price;
}

// await: current is PositiveOrZeroNumber, the resolved type of lookupPrice.
export async function discounted(price: PositiveOrZeroNumber, discount: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  const current = await lookupPrice(price);
  const lowestPrice = 0;
  return discount >= current ? lowestPrice : current - discount;
}

// A function that is not async: Promise.resolve(price) resolves to price.
export function resolvedLater(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return Promise.resolve(price);
}

// An async function that returns the promise of a project function resolves
// to what that promise resolves to.
export async function forwarded(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return lookupPrice(price);
}

// Promise.all over an array literal: the tuple of the resolved values.
export async function cheaper(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  const prices = await Promise.all([lookupPrice(first), lookupPrice(second)]);
  return prices[0] <= prices[1] ? prices[0] : prices[1];
}

// A value from outside the analysis is unanalysed: the guard proves it.
export async function parsedPrice(read: () => Promise<number>): Promise<PositiveOrZeroNumber> {
  const value = await read();
  const lowestPrice = 0;
  if (!Number.isFinite(value) || value < lowestPrice) {
    throw new RangeError("invalid price");
  }
  return value;
}

// An object resolves field by field.
export async function priced(name: string, price: PositiveOrZeroNumber): Promise<Item> {
  const current = await lookupPrice(price);
  return { name, price: current };
}

// then with an inline callback that declares its result: the promise
// resolves to a value of that result type.
export async function halved(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  const half = await lookupPrice(price).then((value: PositiveOrZeroNumber): PositiveOrZeroNumber => value / 2);
  return half;
}

// The declared resolved type of a callee is a hypothesis, also for a
// callback parameter; the resolution check of the function catches a
// callback whose promise breaks it.
export async function fromSource(read: () => Promise<PositiveOrZeroNumber>): Promise<PositiveOrZeroNumber> {
  return read();
}

export async function itemFrom(read: () => Promise<Item>): Promise<Item> {
  const item = await read();
  return item;
}
