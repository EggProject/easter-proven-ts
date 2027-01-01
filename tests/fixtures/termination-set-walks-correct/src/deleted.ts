interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids = new Set(tree.children); for (const child of tree.children) { if (child.value < 0) { kids.delete(child); } } for (const kid of kids) { sum += walk(kid); } return sum; }
