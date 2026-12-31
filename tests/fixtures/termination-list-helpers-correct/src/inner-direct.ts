interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(root: Tree): number { let sum = 0; const open: Tree[] = [root]; while (open.length > 0) { const tree = open.pop(); if (tree === undefined) { break; } sum += tree.value; const kids: Tree[] = []; for (const child of tree.children) { kids.push(child); open.push(child); } } return sum; }
