interface Tree { readonly value: number; readonly childrenOf22: readonly Tree[] }
interface Step { readonly nextOf22: Step | null }
const shared: Tree[] = [];
function f(tree: Tree, depth: Step): number { const stack = shared; if (depth.nextOf22 === null) { stack.push(tree); return 0; } while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return 1; } f(tree, depth.nextOf22); } return 1; }
export function run(): number { shared.push({ value: 1, childrenOf22: [{ value: 2, childrenOf22: [{ value: 3, childrenOf22: [] }] }, { value: 4, childrenOf22: [] }] }); return f({ value: 1, childrenOf22: [{ value: 2, childrenOf22: [{ value: 3, childrenOf22: [] }] }, { value: 4, childrenOf22: [] }] }, { nextOf22: { nextOf22: null } }); }
