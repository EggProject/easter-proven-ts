import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced<Price> {
  readonly price: Price;
}
interface Tea extends Priced<PositiveOrZeroNumber> {
  readonly name: string;
}
export function tea(): Tea {
  return { name: "tea", price: 1 };
}

export function teaWrong(): Tea {
  return { name: "tea", price: -1 };
}
