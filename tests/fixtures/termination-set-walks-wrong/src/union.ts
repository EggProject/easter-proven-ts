interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids = new Set(tree.children); const all = kids.union(new Set([tree])); for (const kid of all) { sum += walk(kid); } return sum; }
