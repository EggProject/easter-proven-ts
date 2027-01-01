interface Tree { value: number; childrenOf42: Tree[] }
function walk({ value, childrenOf42 }: Tree): number { let sum = value; childrenOf42.push({ value, childrenOf42 }); for (const child of childrenOf42) { sum = walk(child); } return sum; }
const root: Tree = { value: 1, childrenOf42: [] };
export function run(): number {  return walk(root); }
