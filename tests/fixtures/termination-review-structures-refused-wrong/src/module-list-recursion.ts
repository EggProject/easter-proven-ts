interface Tree { readonly value: number; readonly childrenOf19: readonly Tree[] }
interface Step { readonly nextOf19: Step | null }
const stack: Tree[] = [];
function f(tree: Tree, depth: Step): number { stack.push(tree); if (depth.nextOf19 === null) { return 0; } while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return 1; } f(tree, depth.nextOf19); } return 1; }
export function run(): number { return f({ value: 1, childrenOf19: [{ value: 2, childrenOf19: [{ value: 3, childrenOf19: [] }] }, { value: 4, childrenOf19: [] }] }, { nextOf19: { nextOf19: null } }); }
