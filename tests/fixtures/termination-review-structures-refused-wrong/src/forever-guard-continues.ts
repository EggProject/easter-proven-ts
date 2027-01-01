interface Tree { readonly value: number; readonly childrenOf12: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; while (true) { const node = stack.pop(); if (node === undefined) { if (n > 5) { break; } continue; } stack.push(...node.childrenOf12); } return n; }
export function run(): number { return f({ value: 1, childrenOf12: [{ value: 2, childrenOf12: [{ value: 3, childrenOf12: [] }] }, { value: 4, childrenOf12: [] }] }); }
