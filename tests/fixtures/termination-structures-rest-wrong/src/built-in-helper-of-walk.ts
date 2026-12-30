interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function grow(tree: Tree): void { tree.children.push({ value: 2, children: [] }); }
function walk(tree: Tree): number { let sum = tree.value; grow(tree); for (const child of tree.children.slice()) { sum += walk(child); } return sum; }
export function run(): number { return walk({ value: 1, children: [] }); }
