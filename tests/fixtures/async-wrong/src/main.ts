import type { NonNegative } from "@easter-proven-ts/types";

// Each resolved value can break its contract: z3 finds a counterexample.

type Item = { readonly name: string; readonly price: NonNegative };

async function lookupPrice(price: NonNegative): Promise<NonNegative> {
  return price;
}

export async function discounted(price: NonNegative, discount: NonNegative): Promise<NonNegative> {
  const current = await lookupPrice(price);
  return current - discount;
}

export function resolvedLater(price: NonNegative): Promise<NonNegative> {
  return Promise.resolve(price - 1);
}

export async function difference(first: NonNegative, second: NonNegative): Promise<NonNegative> {
  const prices = await Promise.all([lookupPrice(first), lookupPrice(second)]);
  return prices[0] - prices[1];
}

export async function priced(name: string, price: NonNegative, discount: NonNegative): Promise<Item> {
  const current = await lookupPrice(price);
  return { name, price: current - discount };
}
