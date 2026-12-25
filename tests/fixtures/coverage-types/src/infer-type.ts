import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type ElementOf<List> = List extends readonly (infer Element)[] ? Element : never;
export function price(): ElementOf<readonly PositiveOrZeroNumber[]> {
  return 1;
}

export function priceWrong(): ElementOf<readonly PositiveOrZeroNumber[]> {
  return -1;
}
