import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Tree { readonly children: readonly Tree[] }
export function f(tree: Tree): PositiveOrZeroNumber { let count = 1; for (const child of tree.children) { count = count + f(child); } return 1; }
