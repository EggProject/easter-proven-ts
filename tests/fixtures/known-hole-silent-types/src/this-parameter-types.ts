import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function priceOf(this: { readonly price: PositiveOrZeroNumber }): number {
  return 1;
}
export function item(): ThisParameterType<typeof priceOf> {
  return { price: -1 };
}
export function reader(): OmitThisParameter<typeof priceOf> {
  return priceOf.bind({ price: 1 });
}
