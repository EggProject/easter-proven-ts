// The value comes from a caller outside of the program: the function ends for every value without a cycle, and the emitted code refuses every other one.

import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Node { readonly next: Node | undefined }
export function walkNode(first: Node): PositiveOrZeroNumber { let current: Node | undefined = first; while (current !== undefined) { current = current.next; } return 1; }

interface Tree { readonly children: readonly Tree[] }
export function walkTree(tree: Tree): PositiveOrZeroNumber { let count = 1; for (const child of tree.children) { count = count + walkTree(child); } return 1; }
