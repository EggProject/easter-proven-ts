interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
function put(into: Set<Tree>, one: Tree): void { into.add(one); } export function walk(tree: Tree): number { let sum = tree.value; const kids = new Set(tree.children); put(kids, tree); for (const kid of kids) { sum += walk(kid); } return sum; }
