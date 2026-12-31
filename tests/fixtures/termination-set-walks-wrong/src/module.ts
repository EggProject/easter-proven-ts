interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
const kids = new Set<Tree>(); export function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { kids.add(child); } for (const kid of kids) { sum += walk(kid); } return sum; }
