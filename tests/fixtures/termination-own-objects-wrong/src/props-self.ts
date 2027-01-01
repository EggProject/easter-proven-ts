interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk({ tree }: { readonly tree: Tree }): number { let sum = tree.value; for (const child of tree.children) { const props = { tree: child.value > 5 ? child : tree }; sum += walk(props); } return sum; }
export function run(): number { return walk({ tree: { value: 1, children: [{ value: 2, children: [] }] } }); }
