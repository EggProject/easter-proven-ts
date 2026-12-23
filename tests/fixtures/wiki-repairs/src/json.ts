import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly name: NonEmptyString; readonly price: PositiveOrZeroNumber };

export function readItem(text: string): Item {
  const data = JSON.parse(text) as { readonly name: string; readonly price: number };
  const name = data.name;
  const price = data.price;
  if (typeof name !== "string" || name.length === 0) {
    throw new RangeError("invalid name");
  }
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return { name, price };
}
