export interface Tree { value: number; childrenOf54: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf54) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf54: [] };
export function run(): number { root.childrenOf54.push({ value: 2, childrenOf54: [] }); root.childrenOf54.forEach(function (): void { const all: Tree[] = arguments[2]; all[0] = root; }); return walk(root); }
