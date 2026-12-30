import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Tree {
  price: PositiveOrZeroNumber;
  parent?: Tree;
  children: Tree[];
}

// The object holds itself through its child, and the analysis has to end. The
// push adds an object of the element type, so the prices stay as they are.
export function rootOfTwo(): Tree {
  const root: Tree = { price: 5, children: [] };
  const child: Tree = { price: 5, children: [], parent: root };
  root.children.push(child);
  return root;
}
