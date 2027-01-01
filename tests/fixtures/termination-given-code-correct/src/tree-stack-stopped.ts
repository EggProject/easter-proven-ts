interface Tree { readonly value: number; readonly children: Tree[] }
export function walk(tree: Tree, visit: (kid: Tree) => void): number { let count = 0; const open: Tree[] = [tree]; for (const one of open) { visit(one); count += 1; open.push(...one.children); } return count; }
