interface Tree { readonly value: number; readonly children: readonly Tree[] }
function drain(stack: Tree[]): number { while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return 1; } stack.push(...node.children); } return 1; }
export function run(): number { const list: Tree[] = []; list.push({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }); return drain(list) + list.length; }
