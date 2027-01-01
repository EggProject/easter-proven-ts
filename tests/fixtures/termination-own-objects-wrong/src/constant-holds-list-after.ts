interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
export function run(): number { const children: Tree[] = []; const child: Tree = { value: 2, children }; const tree: Tree = { value: 1, children: [] }; tree.children.push(child); children.push(tree); return walk(tree); }
