interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; let at: Tree = tree; const kids = new Set([at]); at = tree.children[0] ?? tree; for (const kid of kids) { sum += walk(kid); } return sum; }
