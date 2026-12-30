export interface Tree { value: number; childrenOf40: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf40) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf40: [] };
export function run(): number { Object.values(root).forEach((list: number | Tree[]): void => { if (typeof list !== "number") { list.push(root); } }); return walk(root); }
