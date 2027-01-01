interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [] }; const child: Tree = { value: 2, children: [] }; link(); tree.children.push(child); return walk(tree); function link(): void { child.children.push(tree); } }
