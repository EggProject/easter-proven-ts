interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [] }; for (let index = 0; index < 3; index++) { const child: Tree = { value: index, children: [] }; tree.children.push(child); } return walk(tree); }
