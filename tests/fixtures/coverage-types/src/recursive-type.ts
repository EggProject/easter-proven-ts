import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Tree {
  readonly price: PositiveOrZeroNumber;
  readonly children: readonly Tree[];
}
export function leaf(): Tree {
  return { children: [], price: 1 };
}
export function treeWrong(): Tree {
  return { children: [{ children: [], price: -1 }], price: 1 };
}
