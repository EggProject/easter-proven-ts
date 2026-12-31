interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids = new Set(tree.children); const add = (): void => { kids.add(tree); }; add(); for (const kid of kids) { sum += walk(kid); } return sum; }
