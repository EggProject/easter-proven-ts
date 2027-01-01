export interface Tree { value: number; childrenOf57: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf57) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf57: [] };
export function run(): number { root.childrenOf57.push({ value: 2, childrenOf57: [] }); root.childrenOf57.forEach((child: Tree, index: number, all: Tree[]): void => { all[index] = root; }); return walk(root); }
