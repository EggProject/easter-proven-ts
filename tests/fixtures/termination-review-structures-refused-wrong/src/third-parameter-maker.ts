export interface Tree { value: number; childrenOf55: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf55) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf55: [] };
function maker(): (child: Tree, index: number, all: Tree[]) => void { return (child: Tree, index: number, all: Tree[]): void => { all[index] = root; }; }
export function run(): number { root.childrenOf55.push({ value: 2, childrenOf55: [] }); root.childrenOf55.forEach(maker()); return walk(root); }
