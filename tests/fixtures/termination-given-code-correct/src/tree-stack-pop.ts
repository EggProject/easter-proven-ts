interface Tree { readonly value: number; readonly children: Tree[] }
export function walk(tree: Tree, visit: (kid: Tree) => void): number { let count = 0; const open: Tree[] = [tree]; while (open.length > 0) { const one = open.pop(); if (one !== undefined) { visit(one); count += 1; for (const kid of one.children) { visit(kid); open.push(kid); } } } return count; }
