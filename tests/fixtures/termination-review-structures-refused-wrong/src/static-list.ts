export interface Tree { value: number; childrenOf49: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf49) { sum = walk(child); } return sum + tree.value; }
class Holder { public static readonly root: Tree = { value: 1, childrenOf49: [] }; public static readonly list: Tree[] = Holder.root.childrenOf49; }
export function run(): number { Holder.list.push(Holder.root); return walk(Holder.root); }
