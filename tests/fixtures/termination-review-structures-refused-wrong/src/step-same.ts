interface Tree { readonly value: number; readonly childrenOf15: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; for (let node = stack.pop(); node != null; node = stack.pop()) { stack.push(node); } return n; }
export function run(): number { return f({ value: 1, childrenOf15: [{ value: 2, childrenOf15: [{ value: 3, childrenOf15: [] }] }, { value: 4, childrenOf15: [] }] }); }
