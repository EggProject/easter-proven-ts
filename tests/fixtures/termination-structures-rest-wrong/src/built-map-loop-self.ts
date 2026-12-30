interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children.slice()) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [] }; const byName = new Map<string, Tree[]>(); byName.set("a", tree.children); for (const [name, list] of byName) { if (name !== "") { list.push(tree); } } return walk(tree); }
