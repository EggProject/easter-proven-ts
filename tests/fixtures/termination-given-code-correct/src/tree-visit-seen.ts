interface Tree { readonly value: number; readonly children: Tree[] }
export function walk(tree: Tree, visit: (kid: Tree) => void): number { const seen = new Set<Tree>(); const open: Tree[] = [tree]; while (open.length > 0) { const one = open.pop(); if (one !== undefined && !seen.has(one)) { seen.add(one); visit(one); open.push(...one.children); } } return seen.size; }
