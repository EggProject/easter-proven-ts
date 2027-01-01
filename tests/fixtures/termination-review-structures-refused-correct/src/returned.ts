interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(tree: Tree): Tree[] { const stack: Tree[] = [tree]; while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return stack; } stack.push(...node.children); } return stack; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }).length; }
