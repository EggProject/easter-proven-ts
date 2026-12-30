interface Tree { value: number; childrenOf41: Tree[] }
function walk({ value, childrenOf41 }: Tree): number { let sum = value; for (const child of childrenOf41) { sum = walk(child); } return sum; }
const root: Tree = { value: 1, childrenOf41: [] };
export function run(): number { root.childrenOf41.push(root); return walk(root); }
