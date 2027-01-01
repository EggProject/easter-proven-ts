interface Tree { readonly value: number; children: Tree[] }
function drain(stack: Tree[]): number { while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return 1; } stack.push(...node.children); } return 1; }
export function run(): number { const loop: Tree = { value: 1, children: [] }; loop.children.push(loop); const list: Tree[] = []; list.push(loop); return drain(list); }
