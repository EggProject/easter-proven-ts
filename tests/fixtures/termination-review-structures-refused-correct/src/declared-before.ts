interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; let node: Tree | undefined; while (stack.length > 0) { node = stack.pop(); if (node === undefined) { return n; } n = node.value; stack.push(...node.children); } return n; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }); }
