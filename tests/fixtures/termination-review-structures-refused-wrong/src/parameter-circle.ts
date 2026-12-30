interface Tree { value: number; childrenOf18: Tree[] }
function drain(stack: Tree[]): number { while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return 1; } stack.push(...node.childrenOf18); } return 1; }
export function run(): number { const root: Tree = { value: 1, childrenOf18: [] }; root.childrenOf18.push(root); return drain([root]); }
