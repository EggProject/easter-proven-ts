export interface Tree { value: number; childrenOf56: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf56) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf56: [] };
function put(child: Tree, index: number, all: Tree[]): void { all[index] = root; }
export function run(): number { root.childrenOf56.push({ value: 2, childrenOf56: [] }); root.childrenOf56.forEach(put); return walk(root); }
