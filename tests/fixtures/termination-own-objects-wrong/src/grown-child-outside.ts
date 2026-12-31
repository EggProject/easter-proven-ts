interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
function grow(tree: Tree, list: Tree[]): void { list.push({ value: 2, children: [] }); tree.children.push(...list); }
export function run(list: Tree[], change: () => void): number { const tree: Tree = { value: 1, children: [] }; grow(tree, list); change(); return walk(tree); }
