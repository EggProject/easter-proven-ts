// own/tsconfig.json lists this file too, so TypeScript counts it as a source of a referenced project.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function read(item: Item, kept: { readonly value: PositiveOrZeroNumber }): PositiveOrZeroNumber {
  const before: number = kept.value;
  // @ts-ignore
  kept.value = item.price;
  return kept.value - before;
}

export function nothing(): string {
  return null;
}
