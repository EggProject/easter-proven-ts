interface Tree { readonly value: number; readonly childrenOf11: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; let node: Tree | undefined; while ((node = stack.pop()) !== null) { if (node !== undefined) { stack.push(...node.childrenOf11); } } return n; }
export function run(): number { return f({ value: 1, childrenOf11: [{ value: 2, childrenOf11: [{ value: 3, childrenOf11: [] }] }, { value: 4, childrenOf11: [] }] }); }
