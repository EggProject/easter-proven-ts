interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
function grow(tree: Tree, child: Tree): void { tree.children.push(child); }
export function run(change: (tree: Tree) => void): number { const tree: Tree = { value: 1, children: [] }; grow(tree, { value: 2, children: [] }); change(tree); return walk(tree); }
