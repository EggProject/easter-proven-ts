interface Tree { readonly value: number; readonly children: Tree[]; readonly up?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children.slice()) { if (child.up !== undefined) { sum += walk(child.up); } } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [] }; tree.children.push({ value: 2, children: [], up: tree }); return walk(tree); }
