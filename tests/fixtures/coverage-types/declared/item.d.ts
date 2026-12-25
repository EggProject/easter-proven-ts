import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export interface DeclaredItem {
  readonly price: PositiveOrZeroNumber;
}

export interface DeclaredTree extends DeclaredItem {
  readonly children: readonly DeclaredTree[];
}
