interface Tree { readonly value: number; readonly children: Tree[] }
export function walk(tree: Tree, visit: (kid: Tree) => void): number { let count = 1; for (const kid of tree.children) { visit(kid); count += walk(kid, visit); } return count; }
