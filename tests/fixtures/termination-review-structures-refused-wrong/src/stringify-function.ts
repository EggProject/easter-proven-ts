export interface Tree { value: number; childrenOf52: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf52) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf52: [] };
export function run(): number { JSON.stringify(root, (key: string, value: number | Tree[] | Tree): number | Tree[] | Tree => { if (key === "childrenOf52" && Array.isArray(value)) { value.push(root); return 0; } return value; }); return walk(root); }
