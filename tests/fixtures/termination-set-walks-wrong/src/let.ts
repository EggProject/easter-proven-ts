interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; let kids = new Set(tree.children); if (sum > 0) { kids = new Set([tree]); } for (const kid of kids) { sum += walk(kid); } return sum; }
