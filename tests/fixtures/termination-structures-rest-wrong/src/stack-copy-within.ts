interface Tree { readonly value: number; children: Tree[] }
export function walk(tree: Tree): number { let sum = 0; const stack: Tree[] = [tree, tree]; while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { break; } stack.push(...node.children); stack.copyWithin(1, 0); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [] }, { value: 4, children: [{ value: 5, children: [] }] }] }); }
