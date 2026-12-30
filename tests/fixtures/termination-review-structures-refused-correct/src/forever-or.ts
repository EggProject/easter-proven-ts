interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; for (;;) { const node = stack.shift(); if (node == null || node.value < 0) { return 3; } n = node.value; stack.push(...node.children); } return n; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }); }
