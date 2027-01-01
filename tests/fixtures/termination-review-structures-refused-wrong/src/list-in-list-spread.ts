export interface Tree { value: number; childrenOf37: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf37) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf37: [] };
export function run(): number { const both = [...[root.childrenOf37]]; for (const list of both) { list.push(root); } return walk(root); }
