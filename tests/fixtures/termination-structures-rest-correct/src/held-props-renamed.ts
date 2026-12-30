interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk({ tree: node }: { readonly tree: Tree }): number { let sum = node.value; for (const child of node.children) { sum += walk({ tree: child }); } return sum; }
export function run(): number { return walk({ tree: { value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] } }); }
