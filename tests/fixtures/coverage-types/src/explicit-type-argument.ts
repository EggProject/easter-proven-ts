import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function counted<Value>(values: readonly Value[]): PositiveOrZeroNumber {
  return values.length;
}
export function used(): PositiveOrZeroNumber {
  return counted<string>(["tea"]);
}
export function usedWrong(): PositiveOrZeroNumber {
  return counted<string>(["tea"]) - 1;
}
