export interface Tree { value: number; childrenOf53: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf53) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf53: [] };
const change = ((key: string, value: number | Tree[] | Tree): number | Tree[] | Tree => { if (key === "childrenOf53" && Array.isArray(value)) { value.push(root); return 0; } return value; }) as object as string[];
export function run(): number { JSON.stringify(root, change); return walk(root); }
