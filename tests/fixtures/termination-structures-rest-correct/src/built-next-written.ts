interface Tree { readonly value: number; readonly kids: Tree[]; after?: Tree }
function chain(tree: Tree): number { let sum = 0; let node: Tree | undefined = tree; while (node !== undefined) { sum += node.value; node = node.after; } return sum; }
export function run(): number { const tree: Tree = { value: 1, kids: [] }; tree.after = { value: 2, kids: [] }; return chain(tree); }
