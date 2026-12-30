import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Tree {
  readonly size: PositiveOrZeroNumber;
  readonly child?: Tree;
}

// The second helper of the recursive type Tree has this name, too.
interface _partsOfTree {
  readonly size: PositiveOrZeroNumber;
}

export function sizeOf(tree: Tree, parts: _partsOfTree): number {
  return tree.size + parts.size;
}
