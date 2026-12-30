interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; while (true) { const node = stack.pop(); if (node !== undefined) { n = node.value; stack.push(...node.children); } else { break; } } return n; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }); }
