interface Tree { readonly value: number; readonly children: readonly Tree[] }
const held: Tree[][] = [];
function f(tree: Tree): number { const stack: Tree[] = [tree]; while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return 1; } stack.push(...node.children); } held.push(stack); return held.length; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }); }
