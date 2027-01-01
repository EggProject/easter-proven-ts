interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(root: Tree): number { let sum = 0; const open: Tree[] = [root]; while (open.length > 0) { const tree = open.pop(); if (tree === undefined) { break; } sum += tree.value; const [first, ...rest] = tree.children; if (first !== undefined) { rest.push(first); } open.push(...rest); } return sum; }
