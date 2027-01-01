interface Tree { readonly value: number; readonly kids: Tree[]; after?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.kids.slice()) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, kids: [] }; const byName = new Map<string, Tree[]>(); byName.set("a", tree.kids); if (byName.has("a") && byName.size > 3) { byName.clear(); } return walk(tree); }
