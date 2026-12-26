import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Product {
  price: number;
}
function lower(products: Product[]): void {
  for (const product of products) {
    const [first] = [product];
    first.price = -1;
  }
}
function total(products: Product[]): number {
  let sum = 0;
  for (const product of products) {
    sum += product.price;
  }
  return sum;
}
export function kept(): PositiveOrZeroNumber {
  const product: Product = { price: 1 };
  total([product]);
  return product.price;
}
export function keptWrong(): PositiveOrZeroNumber {
  const product: Product = { price: 1 };
  lower([product]);
  return product.price;
}
