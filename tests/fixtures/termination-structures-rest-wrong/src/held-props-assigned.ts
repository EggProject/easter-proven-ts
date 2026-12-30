interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk({ tree, first }: { readonly tree: Tree; readonly first: Tree }): number { tree = first; let sum = tree.value; for (const child of tree.children) { sum += walk({ tree: child, first }); } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }; return walk({ tree, first: tree }); }
