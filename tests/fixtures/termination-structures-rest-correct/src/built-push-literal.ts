interface Tree { readonly value: number; readonly kids: Tree[] }
function walk(tree: Tree): number { let sum = tree.value; for (const child of tree.kids) { sum += walk(child); } return sum; }
export function run(): number { const tree: Tree = { value: 1, kids: [] }; tree.kids.push({ value: 2, kids: [] }); return walk(tree); }
