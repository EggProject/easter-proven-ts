interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids = new Set(tree.children); const name: 'add' = 'add'; kids[name](tree); for (const kid of kids) { sum += walk(kid); } return sum; }
