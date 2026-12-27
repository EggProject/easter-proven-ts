import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Store {
  readonly keep?: (price: PositiveOrZeroNumber) => number;
}
export function ofAFunction(keep?: (price: PositiveOrZeroNumber) => number): number {
  return keep?.(-1) ?? 0;
}
export function ofAField(store: Store): number {
  return store.keep?.(-1) ?? 0;
}
