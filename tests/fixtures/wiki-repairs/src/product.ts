import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@easter-proven-ts/types";

type Price = NonNegative;

interface Product {
  readonly name: NonEmptyString;
  readonly price: Price;
  readonly stock: PositiveInt;
  readonly discount?: Percent;
}

export function priceOf(product: Product): Price {
  const discount = product.discount;
  if (discount === undefined) {
    return product.price;
  }
  return product.price * (1 - discount / 100);
}
