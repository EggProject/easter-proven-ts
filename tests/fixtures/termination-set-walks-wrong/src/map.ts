interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids = new Set(new Map([[1, tree]]).values()); for (const kid of kids) { sum += walk(kid); } return sum; }
