interface Tree { readonly value: number; readonly childrenOf16: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return n; } for (let i = 0; i < node.childrenOf16.length; i += 0) { const child = node.childrenOf16[i]; if (child !== undefined) { stack.push(child); } } } return n; }
export function run(): number { return f({ value: 1, childrenOf16: [{ value: 2, childrenOf16: [{ value: 3, childrenOf16: [] }] }, { value: 4, childrenOf16: [] }] }); }
