interface Tree { readonly value: number; readonly childrenOf14: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; let node: Tree | undefined; while (stack.length > 0) { node = stack.pop(); node = tree; stack.push(node); } return n; }
export function run(): number { return f({ value: 1, childrenOf14: [{ value: 2, childrenOf14: [{ value: 3, childrenOf14: [] }] }, { value: 4, childrenOf14: [] }] }); }
