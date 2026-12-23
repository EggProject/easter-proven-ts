import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function readPrice(text: string): PositiveOrZeroNumber {
  const data = JSON.parse(text) as { readonly price: unknown };
  const price = data.price;
  if (typeof price !== "number" || !Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}
