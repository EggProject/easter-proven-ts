interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
function chain(tree: Tree): number { let sum = 0; let node: Tree | undefined = tree; while (node !== undefined) { sum += node.value; node = node.next; } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [] }; tree.next = { value: 2, children: [], next: tree }; return chain(tree); }
