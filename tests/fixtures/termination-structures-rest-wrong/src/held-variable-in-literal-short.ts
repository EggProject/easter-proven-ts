interface Tree { readonly value: number; children: Tree[] }
function drain(stack: Tree[]): number { while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return 1; } stack.push(...node.children); } return 1; }
export function run(): number { const children: Tree[] = []; const root: Tree = { value: 1, children }; children.push(root, root); return drain(children); }
