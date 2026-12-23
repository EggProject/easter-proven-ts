import type { NonEmptyString, NonNegative } from "@easter-proven-ts/types";

type Item = { readonly name: NonEmptyString; readonly price: NonNegative };

export function readItem(text: string): Item {
  const data = JSON.parse(text) as { readonly name: unknown; readonly price: unknown };
  const name = String(data.name);
  const price = Number(data.price);
  if (typeof data.name !== "string" || name.length === 0) {
    throw new RangeError("invalid name");
  }
  if (typeof data.price !== "number" || !Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return { name, price };
}
