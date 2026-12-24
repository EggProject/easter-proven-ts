import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Product {
  price: number;
}
export function writtenBack(): PositiveOrZeroNumber {
  const product: Product = { price: 1 };
  product.price = 5;
  return product.price;
}
