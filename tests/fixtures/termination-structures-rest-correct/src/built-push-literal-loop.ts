interface Tree { readonly value: number; readonly kids: Tree[] }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.kids) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, kids: [] }; for (const value of [1, 2, 3]) { tree.kids.push({ value, kids: [] }); } return walk(tree); }
