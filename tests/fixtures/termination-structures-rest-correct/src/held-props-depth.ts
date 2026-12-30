interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk({ tree, depth = 0 }: { readonly tree: Tree; readonly depth?: number }): number { let sum = tree.value; for (const child of tree.children) { sum += walk({ tree: child, depth: depth + 1 }); } return sum; }
export function run(): number { return walk({ tree: { value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] } }); }
