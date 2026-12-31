interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids = new Set(tree.children); for (const kid of kids) { kids.add({ value: 1, children: [] }); sum += kid.value; } return sum; }
