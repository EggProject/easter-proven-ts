import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function kept(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price;
}
export function applied(): PositiveOrZeroNumber {
  return Reflect.apply(kept, undefined, [1]);
}
export function appliedWrong(): PositiveOrZeroNumber {
  return Reflect.apply(kept, undefined, [-1]);
}
