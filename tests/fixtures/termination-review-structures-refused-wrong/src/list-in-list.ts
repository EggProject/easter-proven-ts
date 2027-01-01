export interface Tree { value: number; childrenOf38: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf38) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf38: [] };
export function run(): number { const both = [root.childrenOf38]; both[0]!.push(root); return walk(root); }
