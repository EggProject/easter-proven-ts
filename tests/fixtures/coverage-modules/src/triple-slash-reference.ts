/// <reference lib="esnext" />
/// <reference path="../referenced/prices.d.ts" />
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function read(): PositiveOrZeroNumber {
  const lowest: ReferencedPrice = 1;
  return lowest;
}
export function readWrong(): PositiveOrZeroNumber {
  const lowest: ReferencedPrice = -1;
  return lowest;
}
