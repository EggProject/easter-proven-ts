import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price?: PositiveOrZeroNumber;
}
type Complete<Type> = { -readonly [Key in keyof Type]-?: Type[Key] };
export function item(): Complete<Item> {
  return { price: -1 };
}
