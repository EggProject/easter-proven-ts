export interface Tree { value: number; childrenOf58: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf58) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf58: [] };
export function run(): number { root.childrenOf58.push({ value: 2, childrenOf58: [] }); root.childrenOf58.forEach((...given: [Tree, number, Tree[]]): void => { given[2][0] = root; }); return walk(root); }
