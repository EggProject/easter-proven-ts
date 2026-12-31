interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function start(tree: Tree): number { const kids = new Set<Tree>(); function walk(one: Tree): number { let sum = one.value; for (const child of one.children) { kids.add(child); } for (const kid of kids) { sum += walk(kid); } return sum; } return walk(tree); }
