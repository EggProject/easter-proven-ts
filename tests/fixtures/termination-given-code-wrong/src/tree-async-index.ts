interface Tree { readonly value: number; readonly children: Tree[] }
export async function walk(tree: Tree, visit: (kid: Tree) => void): Promise<number> { let count = 1; for (let index = 0; index < tree.children.length; index++) { const kid = tree.children[index]; if (kid !== undefined) { visit(kid); await Promise.resolve(); count += await walk(kid, visit); } } return count; }
