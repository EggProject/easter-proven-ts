interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [] }; const child: Tree = { value: 2, children: [] }; for (let index = 0; index < 2; index++) { tree.children.push(child); for (const kid of tree.children) { kid.children.push(kid); } } return walk(tree); }
