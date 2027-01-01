interface Tree { readonly value: number; children: Tree[] }
function walk({ tree }: { readonly tree: Tree }): number { let sum = tree.value; for (const child of tree.children) { sum += walk({ tree: child }); } return sum; }
export function run(): number { const root: Tree = { value: 1, children: [] }; root.children.push(root); return walk({ tree: root }); }
