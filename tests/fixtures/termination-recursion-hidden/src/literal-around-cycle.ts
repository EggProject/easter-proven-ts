import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Tree { readonly children: readonly Tree[]; }
function walk(tree: Tree): PositiveOrZeroNumber { tree.children.map((child: Tree): PositiveOrZeroNumber => walk(child)); return 1; }
export function f(): PositiveOrZeroNumber { const children: Tree[] = []; const inner: Tree = { children }; children.push(inner); return walk({ children: [inner] }); }
