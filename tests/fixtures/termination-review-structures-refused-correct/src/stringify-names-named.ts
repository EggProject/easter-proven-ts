interface Tree { readonly value: number; readonly children: readonly Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.children) { sum = walk(child); } return sum + tree.value; }
const names: string[] = ["value"];
export function run(): number { const root: Tree = { value: 1, children: [{ value: 2, children: [] }] }; return walk(root) + JSON.stringify(root, names).length; }
