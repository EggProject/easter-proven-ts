interface Tree { readonly value: number; readonly children: readonly Tree[] }
function* all(root: Tree): Generator<Tree> { const open = [root]; while (open.length > 0) { const tree = open.pop(); if (tree !== undefined) { open.push(...tree.children); yield tree; } } }
export function f(root: Tree): number { let sum = 0; for (const tree of all(root)) { sum += tree.value; } return sum; }
