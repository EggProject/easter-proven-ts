import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface First {
  readonly second?: Second;
  readonly price: PositiveOrZeroNumber;
}
interface Second {
  readonly first: First;
}
export function first(): First {
  return { price: 1 };
}
export function holderWrong(price: number): Second {
  return { first: { price } };
}
