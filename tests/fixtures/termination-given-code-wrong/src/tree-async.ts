interface Tree { readonly value: number; readonly children: Tree[] }
export async function walk(tree: Tree, visit: (kid: Tree) => void): Promise<number> { let count = 1; for (const kid of tree.children) { visit(kid); await Promise.resolve(); count += await walk(kid, visit); } return count; }
