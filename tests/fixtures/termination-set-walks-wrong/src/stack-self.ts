interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(root: Tree): number { let sum = 0; const open: Tree[] = [root]; while (open.length > 0) { const tree = open.pop(); if (tree === undefined) { break; } sum += tree.value; const kids = new Set(tree.children); kids.add(tree); open.push(...kids); } return sum; }
