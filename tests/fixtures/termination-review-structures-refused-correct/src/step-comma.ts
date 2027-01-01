interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(tree: Tree): number { let n = 0; const stack: Tree[] = [tree]; for (let node = stack.pop(), depth = 0; node !== undefined; node = stack.pop(), depth++) { n = depth; stack.push(...node.children); } return n; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }); }
