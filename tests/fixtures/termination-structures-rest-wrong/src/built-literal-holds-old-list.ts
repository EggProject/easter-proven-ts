interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children.slice()) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [] }; const children = tree.children; tree.children.push({ value: 2, children }); return walk(tree); }
