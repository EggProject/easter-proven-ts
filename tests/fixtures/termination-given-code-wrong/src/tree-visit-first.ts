interface Tree { readonly value: number; readonly children: Tree[] }
export function walk(tree: Tree, visit: (kid: Tree) => void): number { let count = 1; visit(tree); for (const kid of tree.children) { count += walk(kid, visit); } return count; }
