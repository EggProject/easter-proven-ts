import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}

interface Product {
  price: PositiveOrZeroNumber;
}

interface Draft {
  price: number;
}

interface Loaded {
  product: Product;
  draft: Draft;
}

function load(price: PositiveOrZeroNumber): Loaded {
  const product: Product = { price };
  return { product, draft: { price } };
}

/** The two parts of the result are two objects, so a change of the draft leaves the product as it was. */
export function kept(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const { product, draft } = load(price);
  draft.price = -1;
  return product.price;
}
