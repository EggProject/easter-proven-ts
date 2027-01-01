interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk({ tree }: { readonly tree: Tree }): number { let sum = tree.value; for (const child of tree.children) { sum += walk({ tree: child, ...{ tree, name: 1 } }); } return sum; }
export function run(): number { return walk({ tree: { value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] } }); }
