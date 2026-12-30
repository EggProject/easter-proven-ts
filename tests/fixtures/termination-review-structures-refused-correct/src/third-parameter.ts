interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.children) { sum = walk(child); } return sum + tree.value; }
export function run(): number { const root: Tree = { value: 1, children: [{ value: 2, children: [] }] }; let last = 0; root.children.forEach((child: Tree, index: number, all: readonly Tree[]): void => { last = all.length; }); return walk(root) + last; }
