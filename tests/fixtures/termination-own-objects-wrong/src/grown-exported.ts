interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
export function grow(tree: Tree): void { const child: Tree = { value: 2, children: [] }; tree.children.push(child); }
export function run(outer: Tree, change: () => void): number { grow(outer); const tree: Tree = { value: 1, children: [] }; tree.children.push(...outer.children); change(); return walk(tree); }
