import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type ToArray<Value> = Value extends unknown ? Value[] : never;
export function prices(): ToArray<PositiveOrZeroNumber> {
  return [1];
}

export function pricesWrong(): ToArray<PositiveOrZeroNumber> {
  return [-1];
}
