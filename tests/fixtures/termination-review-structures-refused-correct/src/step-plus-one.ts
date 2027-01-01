interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return n; } for (let i = 0; i < node.children.length; i += 1) { const child = node.children[i]; if (child !== undefined) { stack.push(child); } } } return n; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }); }
