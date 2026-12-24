import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function priceOf(this: { readonly price: PositiveOrZeroNumber }, _fee: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return 1;
}
export function item(): ThisParameterType<typeof priceOf> {
  return { price: -1 };
}
export function reader(): OmitThisParameter<typeof priceOf> {
  return (_fee: PositiveOrZeroNumber): number => -1;
}
