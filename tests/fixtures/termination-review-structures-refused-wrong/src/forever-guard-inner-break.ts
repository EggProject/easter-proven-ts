interface Tree { readonly value: number; readonly childrenOf13: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; while (true) { const node = stack.pop(); for (const one of [1]) { if (node === undefined) { break; } n = one; } if (node !== undefined) { stack.push(...node.childrenOf13); } } return n; }
export function run(): number { return f({ value: 1, childrenOf13: [{ value: 2, childrenOf13: [{ value: 3, childrenOf13: [] }] }, { value: 4, childrenOf13: [] }] }); }
