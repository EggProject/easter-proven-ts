interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function walk(tree: Tree, seen: (one: Tree) => void): number { let sum = tree.value; seen(tree); for (const child of tree.children.slice()) { sum += walk(child, seen); } return sum; }
export function run(): number { return walk({ value: 1, children: [] }, (one: Tree): void => { one.children.push({ value: 2, children: [] }); }); }
