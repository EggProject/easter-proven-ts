interface Tree { readonly value: number; readonly children: readonly Tree[] }
function* all(open: Tree[]): Generator<Tree> { while (open.length > 0) { const tree = open.pop(); if (tree !== undefined) { open.push(...tree.children); yield tree; } } }
export function f(root: Tree): number { const open = [root]; let sum = 0; for (const tree of all(open)) { sum += tree.value; open.push(root); } return sum; }
