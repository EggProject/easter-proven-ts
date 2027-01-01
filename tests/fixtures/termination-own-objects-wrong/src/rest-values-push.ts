interface Tree { readonly value: number; readonly children: Tree[] }
function walk({ tree }: { readonly tree: Tree }): number { let sum = tree.value; const { value, ...rest } = tree; for (const list of Object.values(rest)) { list.push(tree); } for (const child of tree.children) { sum += walk({ tree: child }) + value; } return sum; }
export function run(): number { return walk({ tree: { value: 1, children: [{ value: 2, children: [] }] } }); }
