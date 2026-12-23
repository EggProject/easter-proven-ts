import type {
  NonEmptyString,
  Percent,
  PositiveInteger,
  PositiveOrZeroNumber,
} from "@easter-proven-ts/types";

type Price = PositiveOrZeroNumber;

interface Product {
  readonly name: NonEmptyString;
  readonly price: Price;
  readonly stock: PositiveInteger;
  readonly discount?: Percent;
}

export function priceOf(product: Product): Price {
  const discount = product.discount;
  if (discount === undefined) {
    return product.price;
  }
  return product.price * (1 - discount / 100);
}
