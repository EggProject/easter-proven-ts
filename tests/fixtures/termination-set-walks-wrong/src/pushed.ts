interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; tree.children.push(tree); const kids = new Set(tree.children); for (const kid of kids) { sum += walk(kid); } return sum; }
