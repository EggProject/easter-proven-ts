interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids = new Set<Tree>(); for (const child of tree.children) { if (!kids.has(child)) { kids.add(child); } } for (const kid of kids) { sum += walk(kid); } return sum; }
