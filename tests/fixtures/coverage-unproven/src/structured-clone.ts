import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  readonly price: NonNegative;
}

export function cloned(item: Item): Item {
  return structuredClone(item);
}
