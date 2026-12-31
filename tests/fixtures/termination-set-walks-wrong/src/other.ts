interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree, other: Tree): number { let sum = tree.value; const kids = new Set(tree.children); kids.add(other); for (const kid of kids) { sum += walk(kid, other); } return sum; }
