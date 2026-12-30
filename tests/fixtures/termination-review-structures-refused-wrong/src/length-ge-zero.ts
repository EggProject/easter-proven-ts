interface Tree { readonly value: number; readonly childrenOf10: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; while (stack.length >= 0) { const node = stack.pop(); if (node !== undefined) { stack.push(...node.childrenOf10); } } return n; }
export function run(): number { return f({ value: 1, childrenOf10: [{ value: 2, childrenOf10: [{ value: 3, childrenOf10: [] }] }, { value: 4, childrenOf10: [] }] }); }
