// A declaration file of the project gives global names to JavaScript that no import loads.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function ofModule(): number {
  const price: PositiveOrZeroNumber = Shop.lowest();
  return price;
}

export function ofGlobal(): number {
  const price: PositiveOrZeroNumber = least();
  return price;
}
