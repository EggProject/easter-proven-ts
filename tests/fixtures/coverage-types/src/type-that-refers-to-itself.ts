import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Tree {
  child?: Leaf;
  price: PositiveOrZeroNumber;
}

interface Leaf extends Tree {
  name: string;
}

export function leaf(): Leaf {
  return { name: "tea", price: 1 };
}

export function leafWrong(): Leaf {
  return { name: "tea", price: -1 };
}

export function changedWrong(tree: Tree): void {
  tree.child = { name: "tea", price: -1 };
}
