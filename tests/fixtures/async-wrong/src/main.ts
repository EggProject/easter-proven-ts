import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Each resolved value can break its contract: z3 finds a counterexample.

type Item = { readonly name: string; readonly price: PositiveOrZeroNumber };

async function lookupPrice(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return price;
}

export async function discounted(price: PositiveOrZeroNumber, discount: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  const current = await lookupPrice(price);
  return current - discount;
}

export function resolvedLater(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return Promise.resolve(price - 1);
}

export async function difference(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  const prices = await Promise.all([lookupPrice(first), lookupPrice(second)]);
  return prices[0] - prices[1];
}

export async function priced(name: string, price: PositiveOrZeroNumber, discount: PositiveOrZeroNumber): Promise<Item> {
  const current = await lookupPrice(price);
  return { name, price: current - discount };
}
