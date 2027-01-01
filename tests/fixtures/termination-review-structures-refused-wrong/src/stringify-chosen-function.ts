export interface Tree { value: number; childrenOf51: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf51) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf51: [] };
const change = (key: string, value: number | Tree[] | Tree): number | Tree[] | Tree => { if (key === "childrenOf51" && Array.isArray(value)) { value.push(root); return 0; } return value; };
function text(tree: Tree, by: typeof change | undefined): void { JSON.stringify(tree, by); }
export function run(): number { text(root, change); return walk(root); }
