import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced<Price> {
  readonly price: Price;
}
interface Tea extends Priced<PositiveOrZeroNumber> {
  readonly name: string;
}
export function tea(): Tea {
  return { name: "tea", price: -1 };
}
interface Prices extends Array<PositiveOrZeroNumber> {}
export function prices(): Prices {
  return [-1];
}
