import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function kept(price: PositiveOrZeroNumber): number {
  return price;
}
export function applied(): number {
  return Reflect.apply(kept, undefined, [-1]);
}
