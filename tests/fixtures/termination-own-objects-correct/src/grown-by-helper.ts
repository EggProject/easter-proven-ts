interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.children) { sum += walk(child); } return sum; }
function grow(tree: Tree): void { tree.children.push({ value: 2, children: [] }); }
export function run(): number { const tree: Tree = { value: 1, children: [] }; grow(tree); grow(tree); return walk(tree); }
