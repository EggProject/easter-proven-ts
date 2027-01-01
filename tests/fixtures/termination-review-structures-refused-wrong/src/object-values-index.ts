export interface Tree { value: number; childrenOf39: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf39) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf39: [] };
export function run(): number { const list = Object.values(root)[1]; if (list !== undefined && typeof list !== "number") { list.push(root); } return walk(root); }
