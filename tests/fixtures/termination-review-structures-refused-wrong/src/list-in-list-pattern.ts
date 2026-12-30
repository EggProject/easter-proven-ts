export interface Tree { value: number; childrenOf36: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf36) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf36: [] };
export function run(): number { const [list] = [root.childrenOf36]; list!.push(root); return walk(root); }
